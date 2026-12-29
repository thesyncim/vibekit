package sequence

import (
	"errors"
	"math"
	"testing"
)

func TestCreateAndAlterOptions(t *testing.T) {
	t.Run("TypeDefaults", func(t *testing.T) {
		for _, tc := range []struct {
			dt   string
			low  int64
			high int64
		}{
			{"SMALLINT", math.MinInt16, math.MaxInt16},
			{"INTEGER", math.MinInt32, math.MaxInt32},
			{"BIGINT", math.MinInt64, math.MaxInt64},
		} {
			asc, err := Create(Options{}, tc.dt)
			if err != nil {
				t.Fatalf("%s asc: %v", tc.dt, err)
			}
			if asc.MinValue != 1 || asc.MaxValue != tc.high || asc.Start != 1 || asc.Last != 1 || asc.Called {
				t.Fatalf("%s asc unexpected: %+v", tc.dt, asc)
			}
			desc, err := Create(Options{HasIncrement: true, Increment: -1}, tc.dt)
			if err != nil {
				t.Fatalf("%s desc: %v", tc.dt, err)
			}
			if desc.MinValue != tc.low || desc.MaxValue != -1 || desc.Start != -1 || desc.Last != -1 {
				t.Fatalf("%s desc unexpected: %+v", tc.dt, desc)
			}
		}
	})

	t.Run("AlterDataTypeMovesTypeLimits", func(t *testing.T) {
		st, err := Create(Options{HasOwnedBy: true, OwnedByTable: "t", OwnedByColumn: "c"}, "SMALLINT")
		if err != nil {
			t.Fatal(err)
		}
		if st.OwnerTable != "t" || st.OwnerColumn != "c" {
			t.Fatalf("owner = %q.%q, want t.c", st.OwnerTable, st.OwnerColumn)
		}
		widened, err := st.Alter(Options{HasDataType: true, DataType: "INTEGER", HasOwnedBy: true, OwnedByNone: true})
		if err != nil {
			t.Fatal(err)
		}
		if widened.MaxValue != math.MaxInt32 || widened.OwnerTable != "" || widened.OwnerColumn != "" || widened.ID != st.ID {
			t.Fatalf("widened = %+v", widened)
		}
	})

	t.Run("NoMinMaxAndRestart", func(t *testing.T) {
		st, err := Create(Options{
			HasMinValue: true, MinValue: 5,
			HasMaxValue: true, MaxValue: 20,
			HasStart: true, Start: 10,
			HasCache: true, Cache: 4,
			HasCycle: true, Cycle: true,
		}, "INTEGER")
		if err != nil {
			t.Fatal(err)
		}
		st, err = st.Alter(Options{
			NoMinValue:      true,
			NoMaxValue:      true,
			HasRestart:      true,
			HasRestartValue: true,
			RestartValue:    15,
		})
		if err != nil {
			t.Fatal(err)
		}
		if st.MinValue != 1 || st.MaxValue != math.MaxInt32 || st.Last != 15 || st.Called {
			t.Fatalf("altered = %+v", st)
		}
	})

	t.Run("InvalidOptions", func(t *testing.T) {
		base, err := Create(Options{}, "SMALLINT")
		if err != nil {
			t.Fatal(err)
		}
		for name, opts := range map[string]Options{
			"zero increment":       {HasIncrement: true, Increment: 0},
			"max out of range":     {HasMaxValue: true, MaxValue: math.MaxInt16 + 1},
			"min out of range":     {HasMinValue: true, MinValue: math.MinInt16 - 1},
			"min equals max":       {HasMinValue: true, MinValue: 5, HasMaxValue: true, MaxValue: 5},
			"start out of bounds":  {HasMinValue: true, MinValue: 10, HasStart: true, Start: 5},
			"restart out of range": {HasRestart: true, HasRestartValue: true, RestartValue: 0},
			"zero cache":           {HasCache: true, Cache: 0},
		} {
			if _, err := base.Alter(opts); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: err = %v, want ErrInvalid", name, err)
			}
		}
	})
}
