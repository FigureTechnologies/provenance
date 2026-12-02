* Reject registry changes that would leave more than one address in a role that the entry's authorization
  policies read with `ASSIGNMENT_CURRENT`, since no role change that reads that role could ever be authorized
  again.
