# Import stations, chargers and clients with JMeter

`import-data.jmx` reads three CSV files and creates their rows through the ChargeSpot API:

| Step | CSV | API call |
| --- | --- | --- |
| 0. Admin sign-in | none | `POST /api/v1/auth/login` (admin account) |
| 1. Stations | `data/stations.csv` | `POST /api/v1/admin/stations` |
| 2. Chargers | `data/chargers.csv` | `POST /api/v1/admin/stations/{id}/chargers` |
| 3. Clients | `data/clients.csv` | `POST /api/v1/auth/register` |

The steps run one after another. You can run the plan again safely:

- A station whose name already exists is skipped.
- A charger whose label already exists at that station is skipped.
- A client whose email is already registered is skipped.

## Requirements

- Apache JMeter 5.6 or later, plus Java (the JMeter download page says which version).
- The API running (`npm run dev:api`, port 4000).

## Run it

**Easiest (Windows):** double-click `run-import.bat`, or run `run-import.bat fast` after raising the rate limit
(see below). It runs without the JMeter window and prints any failed rows. It also writes an HTML report to
`results/<time>/report/index.html`. If JMeter isn't in `C:\apache-jmeter-5.6.3` or `C:\Program Files\apache-jmeter-5.6.3`, run `set JMETER_HOME=...` first.

**Into a server:** `run-import.bat chargespot.limogo.xyz` (any host name) imports over HTTPS and asks for that
server's admin email and password. The login is passed to JMeter in a temporary file that is deleted after the run.

> **Java 22 or later:** the JMeter 5.6.3 window crashes with `NoClassDefFoundError: java/applet/Applet` (its dark
> theme needs a Java class that was removed). Use `run-import.bat`, start the window with
> `jmeter.bat -Jjmeter.laf=javax.swing.plaf.metal.MetalLookAndFeel`, or use Java 21.

**In the JMeter window:** File → Open → `tools/jmeter/import-data.jmx`, then press the green Start button. Open
**View Results Tree** to see each row. A red entry shows the API's reason. **Summary Report** shows the totals.

**From the command line** (from `tools/jmeter/`):

```
jmeter -n -t import-data.jmx -l results.jtl
```

To use your own files or settings, add `-J` options:

```
jmeter -n -t import-data.jmx -l results.jtl ^
  -Jstations_csv=C:/data/my-stations.csv -Jclients_csv=C:/data/my-clients.csv ^
  -Jhost=localhost -Jport=4000 -Jadmin_email=admin@chargespot.local -Jadmin_password=Admin@12345
```

| Setting | Default | Meaning |
| --- | --- | --- |
| `host`, `port`, `protocol` | localhost, 4000, http | Where the API is |
| `admin_email`, `admin_password` | the demo admin | Must be an admin account |
| `stations_csv`, `chargers_csv`, `clients_csv` | `data/*.csv` | Relative paths are relative to the `.jmx` file |
| `default_password` | `Client@12345` | Used for clients whose `password` cell is empty |
| `register_per_minute` | 9 | How fast clients are registered (see below) |

In the JMeter window, you can also edit these on the **Settings** element at the top of the plan.

## CSV formats

The first line must be the header shown below; columns can be in any order. Wrap a value in double quotes if it
contains a comma. Save from Excel as **CSV UTF-8**.

**stations.csv**

| Column | Required | Example | Notes |
| --- | --- | --- | --- |
| `name` | yes | Kandy Lake Charging Point | Used to match chargers and to skip existing stations |
| `address` | yes | "12 Dalada Veediya, Kandy" | |
| `city` | yes | Kandy | |
| `lat`, `lng` | yes | 7.2931, 80.6413 | Must be inside Sri Lanka (lat 5.7–10.0, lng 79.4–82.0) |
| `open`, `close` | no | 06:00, 22:00 | Same hours every day. Empty or `00:00`–`24:00` means open 24 hours |
| `closed_days` | no | `sat\|sun` | Days closed: mon tue wed thu fri sat sun, separated by `\|` |
| `amenities` | no | `parking\|cafe` | Any of parking, restroom, cafe, food, wifi, shopping, convenience_store |
| `phone` | no | 0812223344 | Local numbers are converted to +94… |
| `status` | no | active | `active` (default) or `disabled` |
| `description` | no | | Up to 1000 characters |

**chargers.csv**

| Column | Required | Example | Notes |
| --- | --- | --- | --- |
| `station_name` | yes | Kandy Lake Charging Point | Must exactly match a station's name (not case-sensitive) |
| `label` | yes | DC-1 | Up to 20 characters, unique within the station |
| `power_kw` | yes | 60 | 0–400 |
| `current_type` | yes | DC | `AC` or `DC` |
| `connectors` | yes | `CCS2\|CHADEMO` | AC: TYPE2. DC: CCS2, CHADEMO, GBT. Up to 4 |
| `status` | no | available | `available` (default), `maintenance` or `offline` |

**clients.csv**

| Column | Required | Example | Notes |
| --- | --- | --- | --- |
| `full_name` | yes | Kasun Perera | |
| `email` | yes | kasun.perera@example.com | Used to skip clients who are already registered |
| `phone` | no | 0771112233 | Must not belong to another account |
| `password` | no | Client@12345 | At least 8 characters with a letter and a number. Empty = `default_password` |

Clients sign in on the website with their email (or phone) and password.

## The sign-up rate limit

The API allows only `AUTH_RATE_PER_MINUTE` (default 10) sign-ups per minute from one computer. The plan therefore
registers 9 clients a minute, so 100 clients take about 11 minutes. To import faster on your own machine:

1. In `backend/.env`, set `AUTH_RATE_PER_MINUTE=600` and restart the API.
2. Run with `-Jregister_per_minute=500`.
3. Set `AUTH_RATE_PER_MINUTE` back to `10` and restart the API.

A `429` result means the limit was hit: lower `register_per_minute`, then run the plan again. It skips clients that are already registered.

## Notes

- The admin sign-in lasts 15 minutes, which is plenty for stations and chargers. For thousands of stations,
  split the file into smaller ones.
- Only data from the CSV files is sent; the plan never changes or deletes existing stations or users.
- Everything an admin creates appears in the admin panel's **Audit log**.
