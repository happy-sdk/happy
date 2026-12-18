// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package tail_test

import (
	"context"
	"fmt"
	"strings"

	"github.com/happy-sdk/happy/lib/tail"
)

// Filter lines with a plain loop; this is the snippet from the package doc.
func Example_filter() {
	ctx := context.Background()
	input := strings.NewReader("INFO start\nERROR disk full\nINFO ok\nERROR timeout\n")
	for line := range tail.TailReaderLines(ctx, input, 4) {
		if strings.Contains(line, "ERROR") {
			fmt.Println(line)
		}
	}
	// Output:
	// ERROR disk full
	// ERROR timeout
}
