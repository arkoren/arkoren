package asyncapi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"arkoren.dev/core/service/broadcast"
	"arkoren.dev/core/service/queue"
)

// envelopeKind tells which core messaging definition an [Envelope] documents.
type envelopeKind int

const (
	// envelopeNone marks the zero Envelope, which describes nothing.
	envelopeNone envelopeKind = iota

	// envelopeTopic marks an envelope built by [JSONTopic].
	envelopeTopic

	// envelopeJob marks an envelope built by [JSONJob].
	envelopeJob
)

// Envelope is the documented wire shape of a core messaging definition that a
// driver JSON-marshals: a [broadcast.Topic] or a [queue.Job]. Build one with
// [JSONTopic] or [JSONJob] and assign it to [Message.Envelope]. The zero value
// describes nothing, and a value is immutable once built, so it can be shared
// by several documents. Errors found while building it, such as an invalid name
// or an unsupported schema, are carried inside and reported by
// [Document.JSON] when the envelope is used.
//
// Example:
//
//	topic := broadcast.NewTopic[string]("invoice.issued")
//	envelope := asyncapi.JSONTopic(topic, asyncapi.RawSchema(`{"type":"string"}`))
//	_ = asyncapi.Message{
//		Envelope: envelope,
//	}
type Envelope struct {
	// kind says whether the envelope documents a topic or a job.
	kind envelopeKind

	// name is the topic or job name, the constant discriminator of the wire shape.
	name string

	// queue is the job's queue, a second discriminator; empty for topics.
	queue string

	// wire is the complete wire envelope schema.
	wire jsontext.Value

	// logical is the captured schema of the decoded logical payload.
	logical jsontext.Value

	// err is the first error found while building the envelope.
	err error
}

// JSONTopic documents a driver that JSON-marshals broadcast.Message, not every
// possible broadcast transport. The supplied schema describes the decoded
// logical payload; it is captured once into components/schemas/<channel>.<id>.
// The message's x-arkoren-logical-payload annotation is a plain JSON Pointer to
// that component. Standard tools may not display this custom annotation.
//
// The wire payload is a base64 string, not the logical JSON object. Draft 7's
// contentEncoding and contentMediaType are annotations, not decoding validation.
// Invalid topic names and schema errors are deferred to Document.JSON without
// changing publishing behavior. JSON is the default content type; set
// [Message.ContentType] for transports such as MQTT that advertise
// application/octet-stream. A channel rejects duplicate discriminator
// identities; a topic and job cannot share a name because their wire schemas
// overlap. Overlap with raw Payload schemas remains the caller's responsibility.
//
// Example:
//
//	topic := broadcast.NewTopic[string]("invoice.issued")
//	document := asyncapi.New("Billing", "1", {
//		Channels: {
//			"invoices": {
//				Address: topic.Name(),
//				Messages: {
//					"issued": {
//						Envelope: asyncapi.JSONTopic(topic, asyncapi.RawSchema(`{"type":"string"}`)),
//					},
//				},
//			},
//		},
//	})
//	if _, err := document.JSON(); err != nil {
//		log.Fatal(err)
//	}
func JSONTopic[T any](topic broadcast.Topic[T], payload Schema) Envelope {
	envelope := Envelope{
		kind: envelopeTopic,
		name: topic.Name(),
		err:  broadcast.ValidateName(topic.Name()),
	}

	logical, err := captureSchema(payload)
	envelope.logical = logical
	envelope.fail(err)

	properties := envelopeProperties(topic.Name())
	properties["id"] = map[string]any{"type": "string"}

	wire, err := marshalEnvelope(properties, []string{"name", "payload"})
	envelope.wire = wire
	envelope.fail(err)

	return envelope
}

// JSONJob documents a driver that JSON-marshals queue.Message, not a universal
// queue transport. The supplied schema describes the decoded logical payload,
// captured once into components/schemas/<channel>.<id>. The message's
// x-arkoren-logical-payload annotation points to it as a plain JSON Pointer;
// standard tools may not display that annotation.
//
// The complete wire schema uses a base64 payload string. Its Draft 7 content
// annotations do not validate decoded data. Name and queue are constants from
// the job; attempts remains an integer because deliveries can change it.
// Job.Err and schema errors are deferred to Document.JSON, without changing
// dispatch or registration. [Message.ContentType] can override the
// application/json default. A channel rejects duplicate discriminator
// identities; a job and topic cannot share a name, but jobs on different queues
// can. Overlap with raw Payload schemas remains the caller's responsibility.
//
// Example:
//
//	job := queue.NewJob[string]("send-invoice")
//	document := asyncapi.New("Billing", "1", {
//		Channels: {
//			"jobs": {
//				Address: job.Queue(),
//				Messages: {
//					"send": {
//						Envelope: asyncapi.JSONJob(job, asyncapi.RawSchema(`{"type":"string"}`)),
//					},
//				},
//			},
//		},
//	})
//	if _, err := document.JSON(); err != nil {
//		log.Fatal(err)
//	}
func JSONJob[T any](job queue.Job[T], payload Schema) Envelope {
	envelope := Envelope{
		kind:  envelopeJob,
		name:  job.Name(),
		queue: job.Queue(),
		err:   job.Err(),
	}

	logical, err := captureSchema(payload)
	envelope.logical = logical
	envelope.fail(err)

	properties := envelopeProperties(job.Name())
	properties["id"] = map[string]any{"type": "string"}
	properties["queue"] = map[string]any{"type": "string", "const": job.Queue()}
	properties["attempts"] = map[string]any{"type": "integer"}

	wire, err := marshalEnvelope(properties, []string{"id", "name", "queue", "payload", "attempts"})
	envelope.wire = wire
	envelope.fail(err)

	return envelope
}

// fail keeps the first error found while building the envelope.
func (envelope *Envelope) fail(err error) {
	if envelope.err == nil {
		envelope.err = err
	}
}

// envelopeProperties describes the shared fields of JSON-marshaled core
// envelopes. Each call owns its maps; metadata and identity presence are kept
// separate from the required field lists of the two envelope families.
func envelopeProperties(name string) map[string]any {
	return map[string]any{
		"name": map[string]any{"type": "string", "const": name},
		"payload": map[string]any{
			"type": "string", "contentEncoding": "base64", "contentMediaType": "application/json",
		},
		"metadata": map[string]any{
			"type": "object", "additionalProperties": map[string]any{"type": "string"},
		},
	}
}

// marshalEnvelope encodes only the complete wire shape, never the logical
// payload schema. JSON encoding errors are returned for sticky draft capture.
func marshalEnvelope(properties map[string]any, required []string) (jsontext.Value, error) {
	data, err := json.Marshal(map[string]any{
		"type": "object", "properties": properties, "required": required,
	}, json.Deterministic(true))

	return jsontext.Value(data), err
}
