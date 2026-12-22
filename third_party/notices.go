// Package notices includes license texts in both single-file distributions.
package notices

import _ "embed"

//go:embed THIRD_PARTY_NOTICES.txt
var Text string
