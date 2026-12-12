package memory

import (
	"testing"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository/repotest"
)

func TestContract(t *testing.T) {
	repotest.Run(t, func(*testing.T) repository.Repositories { return New() })
}
