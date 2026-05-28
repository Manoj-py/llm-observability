package kafka

// Topic names for the inference logging pipeline.
const (
	// TopicInferenceLogsRaw carries raw log events from the ingestion API to
	// the worker.
	TopicInferenceLogsRaw = "inference.logs.raw"
	// TopicInferenceLogsDLQ holds events the worker could not process (bad
	// payloads), so a poison message never blocks a partition.
	TopicInferenceLogsDLQ = "inference.logs.dlq"

	// DefaultConsumerGroup is the worker consumer group; add worker replicas to
	// this group to scale throughput.
	DefaultConsumerGroup = "ingestion-worker"
)
