locals {
  # Two halves of Cloudflare's 1.1.1.0/24 merge into that block: ["1.1.1.0/24"]
  halves = provider::swiss-knife::cidr_merge(["1.1.1.0/25", "1.1.1.128/25"])

  # Cloudflare's two DNS blocks are not neighbors, so the gap stays: ["1.0.0.0/24", "1.1.1.0/24"]
  gap = provider::swiss-knife::cidr_merge(["1.1.1.0/24", "1.0.0.0/24"])

  # A block inside another block is dropped: ["8.8.0.0/16"]
  nested = provider::swiss-knife::cidr_merge(["8.8.0.0/16", "8.8.8.0/24"])

  # Google Public DNS over IPv4 and IPv6. IPv4 comes first, and bare addresses become CIDRs:
  # ["8.8.4.4/32", "8.8.8.8/32", "2001:4860:4860::8844/128", "2001:4860:4860::8888/128"]
  mixed = provider::swiss-knife::cidr_merge(["2001:4860:4860::8888", "8.8.8.8", "2001:4860:4860::8844", "8.8.4.4"])
}
