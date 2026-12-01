package memory

import (
	"testing"

	"github.com/PaulinhoEletron/cx-case-pipeline/internal/cases"
	"github.com/PaulinhoEletron/cx-case-pipeline/internal/cases/casestest"
)

func TestRepositoryContract(t *testing.T) {
	casestest.RunRepositoryTests(t, func(*testing.T) cases.Repository { return New() })
}
