# ChargeSpot voice service

Places ChargeSpot's phone-verification calls through Asterisk and reports their progress back.
It runs on the Asterisk server, next to Asterisk, and talks to it over AMI on localhost.

```
ChargeSpot API ──POST /calls──────────▶ voice service ──AMI Originate──▶ Asterisk ──SIP──▶ Telnyx ──▶ mobile
  (HttpCaller)  {verification_id,        (this program)   OTP=…, ChannelId=      │
                 phone, code}                │            verification_id        │ AMI events
                                             ◀───────────────────────────────────┘ Newstate, Hangup, …
ChargeSpot API ◀─POST /internal/voice/events─┘
                 {verification_id, status, call_id, hangup_cause}
```

## How a call goes

1. ChargeSpot sends `POST /calls` with `X-Voice-Secret`. The request is validated (UUID, Sri Lankan
   mobile `+947XXXXXXXX`, 4 digits), refused if that verification id was already requested, and queued.
   The answer is `202` straight away.
2. A worker takes it (at most `MAX_CONCURRENT_CALLS` at once, matching the trunk's channel limit) and
   sends AMI `Originate` to `PJSIP/<phone>@telnyx`, context `chargespot-otp`, with the channel variables
   `OTP` and `VERIFICATION_ID`. `ChannelId` is set to the verification id, so every event Asterisk
   sends about this call carries it as `Uniqueid`. The code is then dropped from memory.
3. The dialplan ([asterisk/extensions.conf](asterisk/extensions.conf)) plays the code digit by digit
   from the recorded prompts, with "press 1 to repeat".
4. AMI events become statuses, each sent once and in order to ChargeSpot:

   | AMI event | Status |
   | --- | --- |
   | `Newstate` Ringing | `ringing` |
   | `Newstate` Up | `answered` |
   | `Hangup` after an answer | `completed` |
   | `Hangup` cause 17 before an answer | `busy` |
   | `Hangup` cause 16/18/19/20/21/31 before an answer | `no_answer` |
   | any other `Hangup` before an answer, `OriginateResponse` Failure | `failed` |
   | no hangup within `MAX_CALL_TIME` (the service hangs the call up) | `completed` or `failed` |

   `hangup_cause` is the Q.850 name (`NORMAL_CLEARING`, `USER_BUSY`, …); `call_id` is the Asterisk channel.
   Reports are retried with backoff while ChargeSpot is unreachable or answers 5xx.

The OTP code is never logged; phone numbers are masked in the log (`+9477*****53`).

## API

| Request | Answer |
| --- | --- |
| `POST /calls` + `X-Voice-Secret`, `{"verification_id","phone","code"}` | `202 {"status":"queued"}`; `400 invalid_request`, `401`, `409 duplicate`, `503 asterisk_unavailable` / `queue_full` |
| `GET /health` | `200` when AMI is connected, else `503`; `{"asterisk","active_calls","queued_calls"}` |

## Configuration

Environment variables, see [deploy/voice.env.example](deploy/voice.env.example). Required:
`VOICE_SERVICE_SECRET`, `VOICE_EVENTS_SECRET` (both ≥ 32 characters and different),
`CHARGESPOT_EVENTS_URL`, `AMI_SECRET`.

ChargeSpot's side (`backend/.env`):

```
VOICE_CALLER=http
VOICE_SERVICE_URL=http://<asterisk-server-ip>:8080
VOICE_SERVICE_SECRET=<same as here>
VOICE_EVENTS_SECRET=<same as here>
```

## Develop and test

```bash
cd voice-service
go test ./...
```

Tests use a fake AMI server (`internal/ami`), a fake AMI and reporter (`internal/calls`) and
`httptest` (`internal/httpapi`); no Asterisk is needed.

## Build for the server

From the repo, on any OS (the binary is static, no Go needed on the server):

```powershell
cd voice-service
$env:GOOS="linux"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"
go build -trimpath -ldflags "-s -w" -o bin/chargespot-voice ./cmd/voice
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
```

## Install on the Asterisk server (Rocky Linux)

1. Copy `bin/chargespot-voice` and `deploy/chargespot-voice.service` to the server.
2. Install them and create the service user:
   ```bash
   useradd --system --no-create-home --shell /sbin/nologin chargespot-voice
   install -m 755 /tmp/chargespot-voice /usr/local/bin/chargespot-voice
   install -m 644 /tmp/chargespot-voice.service /etc/systemd/system/chargespot-voice.service
   ```
3. Create `/etc/chargespot-voice/voice.env` from `deploy/voice.env.example` (owner `root`, group
   `chargespot-voice`, mode `640`). `AMI_SECRET` is the `[chargespot]` secret in `manager.conf`.
4. `systemctl daemon-reload && systemctl enable --now chargespot-voice`, then
   `curl -s localhost:8080/health` and `journalctl -u chargespot-voice -f`.
5. Firewall: TCP 8080 only from ChargeSpot's server IP (AWS security group and firewalld). AMI 5038 stays closed.

The traffic between ChargeSpot and this service carries the code. Over the internet, serve HTTPS
(`TLS_CERT_FILE` / `TLS_KEY_FILE`, or a reverse proxy) or use a private network/VPN between the servers.
