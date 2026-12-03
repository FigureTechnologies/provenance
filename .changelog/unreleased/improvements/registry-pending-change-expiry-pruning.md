* Index registry pending role changes by expiration and remove expired changes in the registry
  module's `BeginBlock`, emitting `EventRoleChangeExpired` for each. Approving an expired change that
  has not been pruned yet is rejected, and proposing the same role updates as one replaces it with a
  new pending change.
