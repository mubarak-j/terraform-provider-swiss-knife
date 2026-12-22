locals {
  # NO is the country code for Norway. yamldecode returns true for it. yaml12_decode keeps it a string:
  # ["GB", "NO", "SE"]
  countries = provider::swiss-knife::yaml12_decode("countries: [GB, NO, SE]\n").countries

  # A leading zero does not mean octal, and 0o does: { decimal = 644, octal = 420 }
  modes = provider::swiss-knife::yaml12_decode("decimal: 0644\noctal: 0o644\n")
}
