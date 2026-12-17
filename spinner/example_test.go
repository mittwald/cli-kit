package spinner_test

import (
	"fmt"
	"time"

	"github.com/mittwald/cli-kit/spinner"
)

func ExampleAnimation_Frame() {
	a := spinner.New(time.Second, "[. ]", "[ .]")
	for i := range 3 {
		fmt.Println(a.Frame(time.Duration(i)*time.Second), "Working")
	}
	// Output:
	// [. ] Working
	// [ .] Working
	// [. ] Working
}
