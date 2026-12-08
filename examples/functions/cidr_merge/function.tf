locals {
  # Two halves of a block merge into that block: ["192.0.2.0/24"]
  halves = provider::swiss-knife::cidr_merge(["192.0.2.0/25", "192.0.2.128/25"])

  # A gap stays, so no address is added: ["192.0.2.0/24", "198.51.100.0/24"]
  gap = provider::swiss-knife::cidr_merge(["198.51.100.0/24", "192.0.2.0/24"])

  # A block inside another block is dropped: ["10.0.0.0/8"]
  nested = provider::swiss-knife::cidr_merge(["10.0.0.0/8", "10.1.0.0/16"])

  # IPv4 and IPv6 merge on their own, IPv4 first: ["192.0.2.1/32", "2001:db8::/32"]
  mixed = provider::swiss-knife::cidr_merge(["2001:db8::/33", "192.0.2.1", "2001:db8:8000::/33"])
}
