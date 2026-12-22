## 0.8.0 (December 22, 2026)

FEATURES:

* **New function:** `timezone_convert` converts a timestamp to a named time zone, with daylight saving time.

## 0.7.0 (December 22, 2026)

FEATURES:

* **New function:** `json_encode_pretty` encodes a value as JSON with an indent of two spaces.

## 0.6.0 (December 22, 2026)

FEATURES:

* **New function:** `yaml12_decode` decodes a YAML string with YAML 1.2 rules, so values such as `yes`, `on`, and `NO` stay strings.

## 0.5.0 (December 7, 2026)

FEATURES:

* **New function:** `cidr_merge` merges a list of CIDRs into the smallest list that covers the same addresses.

## 0.4.0 (December 7, 2026)

FEATURES:

* **New function:** `reverse_dns` returns the reverse DNS name for an IP address or a CIDR, or the record name inside a reverse zone.

## 0.3.0 (December 7, 2026)

FEATURES:

* **New function:** `slice` returns part of a list or a tuple, with negative indices and an optional step.
* **New function:** `dotenv_decode` parses `.env` text into a map of strings.

## 0.2.0 (December 1, 2026)

FEATURES:

* **New function:** `yaml_decode_all` decodes a multi-document YAML string into a list with one value per document.

## 0.1.0 (December 1, 2026)

FEATURES:

* **New function:** `raise` fails with a custom error message.
