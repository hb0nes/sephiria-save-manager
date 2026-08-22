// Dumps a decoded save pair as key=value lines for diffing.
package main

import (
	"bufio"
	"fmt"
	"os"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

func main() {
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	for _, p := range os.Args[1:] {
		d, err := savefile.Load(p, savefile.DefaultKey())
		if err != nil {
			fmt.Fprintf(os.Stderr, "skip %s: %v\n", p, err)
			continue
		}
		for _, f := range d.Fields {
			fmt.Fprintf(w, "%s\t%s\n", f.Key, f.Value)
		}
	}
}
