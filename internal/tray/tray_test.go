package tray

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestTray(t *testing.T) { RegisterFailHandler(Fail); RunSpecs(t, "Desktop tray") }
