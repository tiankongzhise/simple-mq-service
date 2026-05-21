package tenant

import "testing"

func TestPGMQNameIsStableAndTenantScoped(t *testing.T) {
	first, err := PGMQName("tenant-a", "Orders")
	if err != nil {
		t.Fatal(err)
	}
	second, err := PGMQName("tenant-a", "Orders")
	if err != nil {
		t.Fatal(err)
	}
	otherTenant, err := PGMQName("tenant-b", "Orders")
	if err != nil {
		t.Fatal(err)
	}

	if first != second {
		t.Fatalf("expected stable name, got %s and %s", first, second)
	}
	if first == otherTenant {
		t.Fatalf("expected different tenant names, got %s", first)
	}
	if len(first) > 47 {
		t.Fatalf("pgmq name too long: %d", len(first))
	}
}

func TestValidateNameRejectsUnsafeNames(t *testing.T) {
	for _, name := range []string{"", "has space", "../x", "abc.def"} {
		if err := ValidateName(name); err == nil {
			t.Fatalf("expected %q to be rejected", name)
		}
	}
	if err := ValidateName("orders_2026-A"); err != nil {
		t.Fatalf("expected valid name: %v", err)
	}
}
