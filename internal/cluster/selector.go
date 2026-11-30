package cluster

import (
	"errors"
	"fmt"
	"hash/fnv"
	"os"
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

// LoadManagersFromEnv carica la lista dei Manager dalla variabile MANAGERS.
// Formato: manager-1=host1:50051,manager-2=host2:50051
func LoadManagersFromEnv() ([]ManagerNode, error) {
	managersConfig := strings.TrimSpace(os.Getenv("MANAGERS"))

	// Compatibilità temporanea con la configurazione precedente.
	if managersConfig == "" {
		managerAddr := strings.TrimSpace(os.Getenv("MANAGER_ADDR"))
		if managerAddr == "" {
			managerAddr = "localhost:50051"
		}

		managers := []ManagerNode{
			{
				ID:      "manager-1",
				Address: managerAddr,
			},
		}

		if err := validateManagers(managers); err != nil {
			return nil, err
		}

		return managers, nil
	}

	entries := strings.Split(managersConfig, ",")
	managers := make([]ManagerNode, 0, len(entries))

	for _, entry := range entries {
		id, address, found := strings.Cut(
			strings.TrimSpace(entry),
			"=",
		)

		if !found {
			return nil, fmt.Errorf(
				"invalid manager configuration: %q",
				entry,
			)
		}

		managers = append(managers, ManagerNode{
			ID:      strings.TrimSpace(id),
			Address: strings.TrimSpace(address),
		})
	}

	if err := validateManagers(managers); err != nil {
		return nil, err
	}

	return managers, nil
}

// validateManagers verifica che la lista sia utilizzabile.
func validateManagers(managers []ManagerNode) error {
	if len(managers) == 0 {
		return ErrNoManager
	}

	// Validazione dei parametri del manager
	seenIDs := make(map[string]struct{}, len(managers))

	for i, manager := range managers {
		id := strings.TrimSpace(manager.ID)
		address := strings.TrimSpace(manager.Address)

		if id == "" || address == "" {
			return fmt.Errorf(
				"%w: manager at index %d",
				ErrInvalidManager,
				i,
			)
		}

		if _, exists := seenIDs[id]; exists {
			return fmt.Errorf(
				"%w: %s",
				ErrDuplicateManagerID,
				id,
			)
		}

		seenIDs[id] = struct{}{}
	}

	return nil
}

func SelectManager(managers []ManagerNode, clientID string) (ManagerNode, error) {
	//TriSpace tratta "blank strings" (es. " ", "\t\n") come se fossero vuote
	if strings.TrimSpace(clientID) == "" {
		return ManagerNode{}, ErrEmptyClientID
	}

	if err := validateManagers(managers); err != nil {
		return ManagerNode{}, err
	}

	hash := hashClientID(clientID)
	index := hash % uint64(len(managers))

	return managers[index], nil
}

// Funzione hash FNV-1a a 64 bit.
func hashClientID(clientID string) uint64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(clientID))
	return hash.Sum64()
}
