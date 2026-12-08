locals {
  # The PTR record name for Google Public DNS: "4.4.8.8.in-addr.arpa"
  ptr_name = provider::swiss-knife::reverse_dns("8.8.4.4")

  # The reverse zone for a CIDR: "8.8.in-addr.arpa"
  zone_name = provider::swiss-knife::reverse_dns("8.8.0.0/16")

  # The record name inside that zone: "4.4"
  record_name = provider::swiss-knife::reverse_dns("8.8.4.4", { zone = "8.8.0.0/16" })

  # The IPv6 reverse zone for Google's 2001:4860::/32 block: "0.6.8.4.1.0.0.2.ip6.arpa"
  ipv6_zone_name = provider::swiss-knife::reverse_dns("2001:4860::/32")
}
