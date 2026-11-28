terraform {
  required_version = ">= 1.6"
}

variable "name" {
  type        = string
  description = "Bucket-style resource name."

  validation {
    condition     = can(regex("^[a-z0-9-]{3,63}$", var.name))
    error_message = "name must be 3-63 lowercase alphanumerics or hyphens."
  }
}

output "normalised_name" {
  value = lower(var.name)
}
