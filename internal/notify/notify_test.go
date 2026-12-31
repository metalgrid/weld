package notify

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"testing"
)

func TestNotify(t *testing.T) { RegisterFailHandler(Fail); RunSpecs(t, "Desktop notifications") }
