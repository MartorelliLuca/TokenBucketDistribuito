package manager

import "testing"

// TestNewManager verifica che il Manager venga creato correttamente.
func TestNewManager(t *testing.T) {
	manager := NewManager()

	if manager == nil {
		t.Fatalf("Manager nil alla creazione")
	}

	if manager.buckets == nil {
		t.Fatalf("Buckets map is nil")
	}

	if len(manager.buckets) != 0 {
		t.Errorf("Expected buckets map to be empty, got %d", len(manager.buckets))
	}
}

func TestCreateBucket(t *testing.T) {
	manager := NewManager()
	err := manager.CreateBucket("client1", 10, 1)
	if err != nil {
		t.Errorf("Errore nella creazione del bucket: %v", err)
	}
}

func TestCreateBucketDuplicate(t *testing.T) {
	manager := NewManager()
	err := manager.CreateBucket("client1", 10, 1)
	if err != nil {
		t.Fatalf("Errore nella creazione del primo bucket: %v", err)
	}

	err = manager.CreateBucket("client1", 10, 1)
	if err == nil {
		t.Errorf("Mancato errore nella creazione del bucket duplicato, avuto nil")
	}
}

func TestCreateBucketEmptyClientID(t *testing.T) {
	manager := NewManager()
	err := manager.CreateBucket("", 10, 1)
	if err == nil {
		t.Errorf("Mancato errore per ID client vuoto, avuto nil")
	}
}

func TestCreateBucketInvalidParameters(t *testing.T) {
	manager := NewManager()
	err := manager.CreateBucket("client1", -10, 1)
	if err == nil {
		t.Errorf("Mancato errore per capacità negativa, avuto nil")
	}
	err = manager.CreateBucket("client2", 10, -1)
	if err == nil {
		t.Errorf("Mancato errore per refill rate negativo, avuto nil")
	}
}

func TestGetBucket(t *testing.T) {
	manager := NewManager()
	manager.CreateBucket("client1", 10, 1)
	bucket, err := manager.getBucket("client1")
	if err != nil {
		t.Errorf("Errore nel recupero del bucket: %v", err)
	}
	if bucket == nil {
		t.Errorf("Mancato bucket non nullo, ottenuto nil")
	}
}

func TestGetBucketNotFound(t *testing.T) {
	manager := NewManager()
	_, err := manager.getBucket("nonexistent_client")
	if err == nil {
		t.Errorf("Client non esistente, ma niente errore, avuto nil")
	}
}
