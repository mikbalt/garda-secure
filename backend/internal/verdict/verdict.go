// Package verdict is the one vocabulary for "does a site's record chain hold"
// (TAQ-72): the hash-link check, the signed-head check, the signer's own record
// and the chain_verify job all produce or read a Verdict.
package verdict

// Outcome is the verdict's class. Its value is the result label of
// sp_chain_verify_runs_total.
type Outcome string

const (
	Valid    Outcome = "valid"    // the chain holds and every signed head holds
	Broken   Outcome = "broken"   // proven: something does not hold
	Unproven Outcome = "unproven" // nothing failed, but nothing signed proves it either
	Error    Outcome = "error"    // the check could not run
)

// Reason says what the verdict is about. Each reason has exactly one Outcome;
// the empty reason is Valid.
type Reason string

const (
	Chain      Reason = "chain"       // broken: an entry, a link or a record does not hold (chain_first_break)
	Head       Reason = "head"        // broken: a signed head does not hold (key, signature, entry, deleted, chain ends before it)
	Stale      Reason = "stale"       // broken: entries after the newest signed head, which is older than the limit
	Unsigned   Reason = "unsigned"    // unproven: the chain has entries and no signed head at all
	Check      Reason = "check"       // error: the database or keyring could not be read
	HeadSource Reason = "head_source" // error: the signer's own record of its heads could not be fetched
)

// Verdict is the result of checking one site's chain. The zero value is Valid.
type Verdict struct {
	Reason Reason
	Seq    int64  // first seq that does not hold (Broken, Unproven); 0 otherwise
	Detail string // what does not hold, in words: for the authenticated app and the CLI, never for metrics or logs
	Err    error  // why the check could not run (Error only)
}

// Outcome is the class of v's reason. An unknown reason is an Error, never Valid.
func (v Verdict) Outcome() Outcome {
	switch v.Reason {
	case "":
		return Valid
	case Chain, Head, Stale:
		return Broken
	case Unsigned:
		return Unproven
	}
	return Error
}
