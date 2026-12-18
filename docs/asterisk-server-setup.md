# Asterisk server setup

How the ChargeSpot telephony server is built: Asterisk 22 on Rocky Linux 8 (AWS EC2), a Telnyx SIP trunk, the recorded IVR prompts, and the Go voice service. Every command runs as root on the Asterisk server unless it says otherwise.

Secrets (the Telnyx password, `AMI_SECRET`, `ARI_PASSWORD`, `VOICE_SECRET`, `CHARGESPOT_EVENTS_SECRET`) are typed on the server only. The files in this branch hold placeholders.

## 1. Server

- EC2 instance with Rocky Linux 8 and an **Elastic IP** (Asterisk advertises it for SIP and RTP).
- AWS security group, inbound:

  | Port | Source | Why |
  |---|---|---|
  | 22/tcp | your IP | SSH |
  | 5060/udp | Telnyx signalling IPs only | SIP from the carrier |
  | 10000-20000/udp | anywhere (or Telnyx media ranges) | call audio (RTP) |
  | 8080/tcp | the ChargeSpot web server's IP only | voice service API |

  AMI (5038) and ARI (8088) listen on 127.0.0.1 and are never opened.

## 2. Build Asterisk 22 from source

```bash
dnf -y install dnf-plugins-core epel-release
dnf config-manager --set-enabled powertools      # "crb" on Rocky Linux 9
dnf -y install wget tar libedit-devel

cd /usr/src
wget https://downloads.asterisk.org/pub/telephony/asterisk/asterisk-22-current.tar.gz
tar xzf asterisk-22-current.tar.gz && cd asterisk-22.*/
contrib/scripts/install_prereq install
./configure --libdir=/usr/lib64 --with-pjproject-bundled --with-jansson-bundled
make menuselect.makeopts
menuselect/menuselect --enable CORE-SOUNDS-EN-ALAW --enable MOH-OPSOUND-ALAW --enable EXTRA-SOUNDS-EN-ALAW menuselect.makeopts
make -j"$(nproc)"
make install
make samples
make config            # systemd unit
ldconfig

groupadd -r asterisk; useradd -r -d /var/lib/asterisk -g asterisk asterisk
chown -R asterisk:asterisk /etc/asterisk /var/{lib,log,spool,run}/asterisk /usr/lib64/asterisk
sed -i 's/^;runuser = asterisk/runuser = asterisk/; s/^;rungroup = asterisk/rungroup = asterisk/' /etc/asterisk/asterisk.conf
systemctl enable --now asterisk
asterisk -rx "core show version"
```

## 3. Configuration files

Copy each file from `voice-service/asterisk/` to `/etc/asterisk/`, fill in the placeholders on the server, then reload.

| File in this branch | Server file | What it does |
|---|---|---|
| `pjsip.conf.example` | `pjsip.conf` | Telnyx trunk: registration, credentials, NAT for AWS, A-law, RFC 4733 DTMF, caller ID |
| `extensions.conf` | `extensions.conf` | IVR for AMI mode (`[chargespot-otp]`), CLI test context, incoming calls hung up |
| `manager.conf.example` | `manager.conf` | AMI user for the voice service, localhost only |
| `http.conf.example` + `ari.conf.example` | `http.conf`, `ari.conf` | Only for ARI mode: HTTP server and ARI user, localhost only |
| `modules.conf.example` | lines in `modules.conf` | Stops unused IAX2 and DUNDi listeners |
| `logger.conf.example` | `logger.conf` | Keeps verbose output (which reveals the digits played) out of the log files |

```bash
chown asterisk:asterisk /etc/asterisk/*.conf
chmod 640 /etc/asterisk/pjsip.conf /etc/asterisk/manager.conf /etc/asterisk/ari.conf
systemctl restart asterisk
asterisk -rx "pjsip show registrations"     # telnyx-reg ... Registered
asterisk -rx "manager show users"            # chargespot
```

Changes to the dialplan alone need only `asterisk -rx "dialplan reload"`.

## 4. Telnyx

1. **SIP connection**, credentials type. Its username and password go in `pjsip.conf`. Once Asterisk registers, the portal shows *Registered*.
2. **Outbound voice profile** with the destination countries allowed, attached to the connection; **channel limit 2** (the voice service's `MAX_CONCURRENT_CALLS`).
3. **Phone number** bought and assigned to the connection, set as the **caller ID override**, and as `callerid` in `pjsip.conf`.

## 5. IVR recordings

The IVR plays 15 prompts from `/var/lib/asterisk/sounds/en/chargespot/`: `intro`, `press-any-key`, `repeat-menu`, `invalid`, `goodbye`, `digit-0` … `digit-9`, in 8 kHz mono A-law.

```bash
dnf -y install --nogpgcheck https://mirrors.rpmfusion.org/free/el/rpmfusion-free-release-8.noarch.rpm
dnf -y install ffmpeg
# copy the recordings to /tmp/recordings (intro.m4a, 0.wav, ... any format ffmpeg reads)
bash voice-service/asterisk/convert-sounds.sh /tmp/recordings
```

Test the prompts with a real call (the extension is the code to read):

```bash
asterisk -rx "channel originate PJSIP/+947XXXXXXXX@telnyx extension 1998@chargespot-otp-cli"
```

## 6. Voice service

Build on any machine with Go 1.22+ (PowerShell on Windows):

```powershell
cd voice-service
$env:GOOS="linux"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"
go build -trimpath -ldflags "-s -w" -o bin/chargespot-voice ./cmd/voice
```

Install on the server:

```bash
useradd -r -s /sbin/nologin chargespot-voice
install -m 755 /tmp/chargespot-voice /usr/local/bin/chargespot-voice
install -d -m 750 -o root -g chargespot-voice /etc/chargespot-voice
install -m 640 -o root -g chargespot-voice voice-service/deploy/voice.env.example /etc/chargespot-voice/voice.env
#   edit /etc/chargespot-voice/voice.env: secrets, CHARGESPOT_EVENTS_URL, CALL_CONTROL=ami|ari
install -m 644 voice-service/deploy/chargespot-voice.service /etc/systemd/system/
restorecon -v /usr/local/bin/chargespot-voice /etc/systemd/system/chargespot-voice.service
systemctl daemon-reload
systemctl enable --now chargespot-voice
curl -s http://127.0.0.1:8080/health
journalctl -u chargespot-voice -f
```

`CALL_CONTROL=ami` (the default) runs the IVR from `extensions.conf`. `CALL_CONTROL=ari` runs it from the Go code in `internal/ari`, and needs `http.conf` and `ari.conf`. See `voice-service/README.md`.

## 7. Firewall on the server (firewalld)

Defence in depth behind the security group: only Telnyx may reach SIP.

```bash
firewall-cmd --permanent --new-zone=telnyx
getent ahosts sip.telnyx.com | awk '{print $1}' | sort -u
# once per address printed:
firewall-cmd --permanent --zone=telnyx --add-source=ADDRESS/32
firewall-cmd --permanent --zone=telnyx --add-port=5060/udp
firewall-cmd --permanent --remove-port=5060/udp
firewall-cmd --permanent --add-port=10000-20000/udp
firewall-cmd --permanent --add-rich-rule='rule family="ipv4" source address="CHARGESPOT_WEB_IP/32" port port="8080" protocol="tcp" accept'
firewall-cmd --reload
firewall-cmd --zone=telnyx --list-all
```

## 8. Checks

```bash
asterisk -rx "pjsip show registrations"   # Registered
asterisk -rx "pjsip show contacts"        # telnyx contact Avail
systemctl status chargespot-voice
ss -ltnp | grep -E '5038|8088|8080'       # 5038 and 8088 on 127.0.0.1 only
```

Then sign up on the website: the phone rings, the code is read, and the journal shows `ringing`, `answered`, `completed`.
