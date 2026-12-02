package control

import "testing"

func testModel() *Model {
	m := &Model{
		Areas: []Area{{
			ID: "A", Name: "Test",
			SwitchIDs: []string{"w1", "w2"},
			SignalIDs: []string{"s1", "s2"},
			RouteIDs:  []string{"r1", "r2"},
		}},
		Switches: []Switch{{ID: "w1"}, {ID: "w2"}},
		Signals:  []Signal{{ID: "s1"}, {ID: "s2"}},
		Routes: []Route{
			{ID: "r1", AreaID: "A", Entry: "s1", Exit: "s2", Locks: map[string]Position{"w1": Left}},
			{ID: "r2", AreaID: "A", Entry: "s2", Exit: "s1", Locks: map[string]Position{"w1": Right}},
		},
	}
	m.Index()
	return m
}

func TestOwnershipRequired(t *testing.T) {
	c := New(testModel())
	if err := c.SetRoute("A", "r1", "alice"); err == nil {
		t.Fatal("expected error before taking control")
	}
	if err := c.TakeControl("A", "alice"); err != nil {
		t.Fatalf("take control: %v", err)
	}
	if err := c.SetRoute("A", "r1", "bob"); err == nil {
		t.Fatal("expected error for non-owner")
	}
	if err := c.SetRoute("A", "r1", "alice"); err != nil {
		t.Fatalf("set route: %v", err)
	}
}

func TestRouteConflict(t *testing.T) {
	c := New(testModel())
	_ = c.TakeControl("A", "alice")
	if err := c.SetRoute("A", "r1", "alice"); err != nil {
		t.Fatalf("r1: %v", err)
	}
	// r2 locks w1 too -> conflict
	if err := c.SetRoute("A", "r2", "alice"); err == nil {
		t.Fatal("expected conflict on w1")
	}
	// locked switch cannot be moved
	if err := c.SetSwitch("A", "w1", "alice", Right); err == nil {
		t.Fatal("expected locked switch error")
	}
	// free switch can be moved
	if err := c.SetSwitch("A", "w2", "alice", Right); err != nil {
		t.Fatalf("w2: %v", err)
	}
	// release unlocks
	if err := c.ReleaseRoute("A", "r1", "alice"); err != nil {
		t.Fatalf("release: %v", err)
	}
	if err := c.SetSwitch("A", "w1", "alice", Right); err != nil {
		t.Fatalf("w1 after release: %v", err)
	}
}

func TestSignalFollowsRoute(t *testing.T) {
	c := New(testModel())
	_ = c.TakeControl("A", "alice")
	_ = c.SetRoute("A", "r1", "alice")
	snap := c.Snapshot()
	if snap.Areas[0].Signals["s1"] != string(Go) {
		t.Errorf("entry signal should be go, got %s", snap.Areas[0].Signals["s1"])
	}
	if snap.Areas[0].Switches["w1"] != string(Left) {
		t.Errorf("w1 should be left, got %s", snap.Areas[0].Switches["w1"])
	}
}
