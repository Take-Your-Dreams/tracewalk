# Fixture traces

`bank.itf.json` is test data for the `itf` and `replay` packages. It is a
genuine trace produced by the Quint model checker — never hand-written —
from the two-account bank spec in `bank.qnt` next to it.

Regenerate it with Quint 0.35.0:

```sh
quint run itf/testdata/bank.qnt \
  --max-steps=12 --seed=42 \
  --out-itf=itf/testdata/bank.itf.json --mbt
```

The trace has 13 states (initial state plus 12 steps) and contains
`#bigint`, `#set`, `#tup` and `#map` values as well as the `--mbt`
metadata fields `mbt::actionTaken` and `mbt::nondetPicks` in every state.
