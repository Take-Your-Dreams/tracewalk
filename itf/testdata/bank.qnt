// Two-account bank used as the tracewalk fixture spec.
//
// Balances start at 0. `deposit` credits one account, `transfer` moves
// funds between accounts, and `interest` doubles the accumulated total
// (which quickly exceeds 2^53 and so exercises `#bigint` in ITF output).
// `recipients` is a set of account ids that ever received funds,
// `lastTransfer` is the (src, dst) tuple of the most recent transfer, and
// `balances` is a map from account id to balance. The spec is written so a
// single `quint run --out-itf --mbt` trace contains `#bigint`, `#set`,
// `#tup` and `#map` values.

module bank {

  var balances: str -> int
  var accumulated: int
  var recipients: Set[str]
  var lastTransfer: (str, str)

  action init = all {
    balances' = Map("alice" -> 0, "bob" -> 0),
    accumulated' = 0,
    recipients' = Set(),
    lastTransfer' = ("none", "none"),
    true
  }

  action deposit = {
    nondet acct = oneOf(Set("alice", "bob"))
    nondet amt = oneOf(Set(1, 2, 3, 4, 5, 6, 7, 8, 9, 10))
    all {
      balances' = balances.set(acct, balances.get(acct) + amt),
      accumulated' = accumulated + amt,
      recipients' = recipients.union(Set(acct)),
      lastTransfer' = lastTransfer,
      true
    }
  }

  action transfer = {
    nondet src = oneOf(Set("alice", "bob"))
    nondet dst = oneOf(Set("alice", "bob"))
    nondet amt = oneOf(Set(1, 2, 3, 4, 5))
    all {
      not(src == dst),
      amt >= 1 and amt <= 5,
      balances.get(src) >= amt,
      balances' = balances.set(src, balances.get(src) - amt)
                            .set(dst, balances.get(dst) + amt),
      accumulated' = accumulated,
      recipients' = recipients.union(Set(dst)),
      lastTransfer' = (src, dst),
      true
    }
  }

  action interest = {
    nondet acct = oneOf(Set("alice", "bob"))
    all {
      balances' = balances.set(acct, balances.get(acct) * 2),
      accumulated' = accumulated * 2 + 1,
      recipients' = recipients.union(Set(acct)),
      lastTransfer' = lastTransfer,
      true
    }
  }

  // Deliberately trivial: the fixture only needs traces that exercise the
  // ITF value forms, not a verified invariant.
  val inv = true

  action step = any { deposit, transfer, interest }
}
