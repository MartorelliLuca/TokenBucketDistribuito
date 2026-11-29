package cluster

import (
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
)

var (
	ErrNoManager          = errors.New("no managers available")
	ErrEmptyClientID      = errors.New(("clientID cannot be empty"))
	ErrInvalidManager     = errors.New("invalid manager node")
	ErrDuplicateManagerID = errors.New("duplicate manager ID")
)

type ManagerNode struct {
	ID      string
	Address string
}

func SelectManager(managers []ManagerNode, clientID string) (ManagerNode, error) {
	if len(managers) == 0 {
		return ManagerNode{}, ErrNoManager
	}

	//TriSpace tratta "blank strings" (es. " ", "\t\n") come se fossero vuote
	if strings.TrimSpace(clientID) == "" {
		return ManagerNode{}, ErrEmptyClientID
	}

	// Validazione dei parametri del manager
	seenIDs := make(map[string]struct{})

	for i, manager := range managers {
		id := strings.TrimSpace(manager.ID)

		if id == "" || strings.TrimSpace(manager.Address) == "" {
			return ManagerNode{}, fmt.Errorf(
				"%w: manager at index %d",
				ErrInvalidManager,
				i,
			)
		}

		if _, exists := seenIDs[id]; exists {
			return ManagerNode{}, fmt.Errorf(
				"%w: %s",
				ErrDuplicateManagerID,
				id,
			)
		}

		seenIDs[id] = struct{}{}
	}

	hash := hashClientID(clientID)
	index := hash % uint64(len(managers))
	return managers[index], nil
}

// Funzione hash FNV-1a a 64 bit:
func hashClientID(clientID string) uint64 {
	hash := fnv.New64a()
	hash.Write([]byte(clientID))
	return hash.Sum64()
}
