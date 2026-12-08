locals {
  # The PTR record name for an address: "3.2.1.10.in-addr.arpa"
  ptr_name = provider::swiss-knife::reverse_dns("10.1.2.3")

  # The reverse zone for a CIDR: "1.10.in-addr.arpa"
  zone_name = provider::swiss-knife::reverse_dns("10.1.0.0/16")

  # The record name inside that zone: "3.2"
  record_name = provider::swiss-knife::reverse_dns("10.1.2.3", { zone = "10.1.0.0/16" })

  # An IPv6 reverse zone: "8.b.d.0.1.0.0.2.ip6.arpa"
  ipv6_zone_name = provider::swiss-knife::reverse_dns("2001:db8::/32")
}
