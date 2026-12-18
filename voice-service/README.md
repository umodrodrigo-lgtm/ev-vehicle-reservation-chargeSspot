# ChargeSpot voice service

Places ChargeSpot's phone-verification calls through Asterisk and reports their progress back.
It runs on the Asterisk server, next to Asterisk, and talks to it on localhost in one of two ways,
chosen with `CALL_CONTROL`:

| | `ami` (default) | `ari` |
| --- | --- | --- |
| Interface | Asterisk Manager Interface, TCP 5038 | Asterisk REST Interface: HTTP + WebSocket, 8088 |
| Who runs the IVR | the dialplan ([asterisk/extensions.conf](asterisk/extensions.conf)) | this service (`internal/ari`), no dialplan needed |
| How the code reaches Asterisk | channel variable `OTP` | never: Asterisk is only told which sound files to play |
| The service sees | channel states and hangups | also every key press and every sound finishing |

Both play the same recorded prompts in the same order, and ChargeSpot sees no difference.

```
                                                ┌─ ami: Originate → dialplan plays the code ─┐
ChargeSpot API ──POST /calls──▶ voice service ──┤                                            ├─▶ Asterisk ──SIP──▶ Telnyx ──▶ mobile
  (HttpCaller)  {verification_id,               └─ ari: POST /channels → Stasis app, the     ┘      │
                 phone, code}       ▲              service plays sounds and reads keys              │
                                    └──────── AMI events / ARI WebSocket events ────────────────────┘
ChargeSpot API ◀─POST /internal/voice/events─ voice service
                 {verification_id, status, call_id, hangup_cause}
```

## How a call goes

1. ChargeSpot sends `POST /calls` with `X-Voice-Secret`. The request is validated (UUID, Sri Lankan
   mobile `+947XXXXXXXX`, 4 digits), refused if that verification id was already requested, and queued.
   The answer is `202` straight away.
2. A worker takes it (at most `MAX_CONCURRENT_CALLS` at once, matching the trunk's channel limit) and
   hands it to the dialer. Either way the channel id is the verification id, so everything Asterisk
   says about the call names it.
   - **AMI:** `Originate` to `PJSIP/<phone>@telnyx`, context `chargespot-otp`, with the channel variables
     `OTP` and `VERIFICATION_ID`. The dialplan plays the code with "press 1 to repeat".
   - **ARI:** `POST /ari/channels/<verification_id>?endpoint=PJSIP/<phone>@telnyx&app=chargespot-otp`.
     When the phone is answered the channel enters the Stasis app `chargespot-otp` and the service runs
     the call (`internal/ari/dialer.go`):

     ```
     answer → wait 1s → "press any key"  ── no key in 10s ──▶ hang up (voicemail never hears the code)
                           │ key
                           ▼
            "your code is" 5 · 7 · 3 · 1 → "press 1 to repeat, 2 to end"
                 ▲                              │ 1 (max 3 repeats)   │ 2 / nothing in 8s    │ other key
                 └──────────────────────────────┘                     ▼                      ▼
                                                              "goodbye", hang up   "invalid option", menu again
                                                                                   (3 wrong keys: goodbye)
     ```

     Each step is one ARI request (`POST /channels/{id}/play/{playbackId}?media=sound:…`), and the
     service waits for the `PlaybackFinished` / `ChannelDtmfReceived` events. A key interrupts the
     prompts but not the code itself. `PRESS_ANY_KEY=false` reads the code straight away.
3. Events become statuses, each sent once and in order to ChargeSpot:

   | AMI event | ARI event | Status |
   | --- | --- | --- |
   | `Newstate` Ringing | `ChannelStateChange` Ringing | `ringing` |
   | `Newstate` Up | `ChannelStateChange` Up / `StasisStart` | `answered` |
   | `Hangup` after an answer | `ChannelDestroyed` after an answer | `completed` |
   | `Hangup` cause 17 before an answer | `ChannelDestroyed` cause 17 | `busy` |
   | `Hangup` cause 16/18/19/20/21/31 before an answer | same causes | `no_answer` |
   | other `Hangup` before an answer, `OriginateResponse` Failure | other causes, originate refused | `failed` |
   | no hangup within `MAX_CALL_TIME` (the service hangs the call up) | same | `completed` or `failed` |

   `hangup_cause` is the Q.850 name (`NORMAL_CLEARING`, `USER_BUSY`, …); `call_id` is the Asterisk channel.
   Reports are retried with backoff while ChargeSpot is unreachable or answers 5xx.

The OTP code is never logged; phone numbers are masked in the log (`+9477*****53`). In ARI mode the
code is kept in memory only until the call ends, and ARI errors never include the request's query
(the sound names spell out the code).

## API

| Request | Answer |
| --- | --- |
| `POST /calls` + `X-Voice-Secret`, `{"verification_id","phone","code"}` | `202 {"status":"queued"}`; `400 invalid_request`, `401`, `409 duplicate`, `503 asterisk_unavailable` / `queue_full` |
| `GET /health` | `200` when Asterisk is connected (AMI logged in / ARI WebSocket open), else `503`; `{"asterisk","active_calls","queued_calls"}` |

## Configuration

Environment variables, see [deploy/voice.env.example](deploy/voice.env.example). Required:
`VOICE_SERVICE_SECRET`, `VOICE_EVENTS_SECRET` (both ≥ 32 characters and different),
`CHARGESPOT_EVENTS_URL`, and `AMI_SECRET` (with `CALL_CONTROL=ami`) or `ARI_PASSWORD` (with `CALL_CONTROL=ari`).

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

No Asterisk is needed:

- `internal/ami` is tested against a fake AMI server.
- `internal/ari` is tested against a fake ARI with a real WebSocket. The tests play whole calls: answer, press a key, repeat, wrong keys, voicemail, busy, reconnect.
- `internal/calls` uses a fake AMI and reporter.
- `internal/httpapi` uses `httptest`.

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
5. Firewall: TCP 8080 only from ChargeSpot's server IP (AWS security group and firewalld). AMI 5038 and
   ARI 8088 stay closed.

### Switch to ARI

1. Turn on Asterisk's HTTP server on localhost and add an ARI user, from
   [asterisk/http.conf.example](asterisk/http.conf.example) and [asterisk/ari.conf.example](asterisk/ari.conf.example)
   (put the real password on the server only), then `asterisk -rx "core reload"`.
   `asterisk -rx "ari show users"` should list `chargespot`, and `asterisk -rx "http show status"`
   should show `127.0.0.1:8088`.
2. In `voice.env`: `CALL_CONTROL=ari` and `ARI_PASSWORD=<the same password>`. Then
   `systemctl restart chargespot-voice`. The log shows `call_control=ari` and `ari: connected`.
   `asterisk -rx "ari show apps"` lists `chargespot-otp`.
3. The recorded sounds stay where they are (`sounds/en/chargespot/`). The `chargespot-otp` dialplan
   context is not used in ARI mode, so you can keep it for switching back (`CALL_CONTROL=ami`).

The traffic between ChargeSpot and this service carries the code. Over the internet, serve HTTPS
(`TLS_CERT_FILE` / `TLS_KEY_FILE`, or a reverse proxy) or use a private network/VPN between the servers.
