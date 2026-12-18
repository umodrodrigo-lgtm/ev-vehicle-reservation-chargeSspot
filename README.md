# ChargeSpot VoIP: phone verification by voice call

The telephony side of ChargeSpot's signup check. When someone signs up, this system calls their mobile and a recorded voice reads them a 4-digit code, which they type on the website.

This branch holds only the VoIP part: the Asterisk configuration and the Go voice service, as they run on the Asterisk server. The web app (signup screens, API, admin panel) lives on the other branches.

## What is here

| Path | What it is |
|---|---|
| [voice-service/](voice-service/) | Go service: takes `POST /calls`, places the call through Asterisk (AMI or ARI), and reports `ringing` / `answered` / `completed` / `busy` / `no_answer` / `failed` back to the web app |
| [voice-service/asterisk/](voice-service/asterisk/) | Asterisk 22 config: Telnyx PJSIP trunk, IVR dialplan, AMI and ARI users, module and logger settings, the prompt conversion script |
| [voice-service/deploy/](voice-service/deploy/) | systemd unit and environment file template |
| [docs/asterisk-server-setup.md](docs/asterisk-server-setup.md) | Building the server step by step: Asterisk from source, Telnyx, recordings, voice service, firewall |

## How a call goes

```
Web app ──POST /calls──▶ voice service ──AMI Originate / ARI──▶ Asterisk 22 ──SIP──▶ Telnyx ──▶ mobile
   ▲                          │
   └──── status events ───────┘   (ringing, answered, completed, busy, no_answer, failed)
```

1. The web app asks for a call with the verification ID, the number (`+947XXXXXXXX`) and the code.
2. The voice service queues it (2 calls at a time, the trunk's channel limit) and dials through Asterisk.
3. When the person answers, the IVR reads the code digit by digit: press 1 to hear it again, 2 to end.
4. Each status goes back to the web app, which shows it live to the user.

## Two call-control modes

| | `CALL_CONTROL=ami` (default) | `CALL_CONTROL=ari` |
|---|---|---|
| IVR runs in | the dialplan, `extensions.conf` | Go code, `voice-service/internal/ari` |
| Code reaches Asterisk | as a channel variable | never; Asterisk only plays files |

## Security

- The code is never logged; phone numbers are masked in logs.
- AMI and ARI listen on localhost only. SIP is open to Telnyx's addresses only; the voice service port to the web server only.
- Secrets live in `/etc/chargespot-voice/voice.env` and `/etc/asterisk/*.conf` on the server, never in git.

## Tests

```bash
cd voice-service
go test ./...
```

The tests play whole calls against a fake Asterisk (AMI and ARI): answered, busy, no answer, wrong keys, dropped connection.
