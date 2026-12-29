package telemetry_test

import (
	"context"
	"fmt"

	"github.com/thesyncim/vibekit/telemetry"
)

func ExampleNewTracer() {
	exp := telemetry.NewInMemoryExporter(8)
	tr := telemetry.NewTracer(telemetry.TracerConfig{
		ServiceName: "example-svc",
		Sampler:     telemetry.AlwaysSample(),
		Exporter:    exp,
	})
	_, span := tr.StartSpan(context.Background(), "query", telemetry.WithAttributes(
		telemetry.AttrString("op", "select"),
	))
	span.End()
	spans := exp.Spans()
	fmt.Println(len(spans), spans[0].Name, spans[0].SpanContext.IsValid())
	// Output:
	// 1 query true
}
