* Reject registry changes that would leave more than one address in a role that the entry's authorization
  policies read with `ASSIGNMENT_CURRENT`, since no role change that reads that role could ever be authorized
  again. Also reject proposing a role change that no set of approvals could authorize, and report an error
  when approving a pending role change that can no longer be applied.
