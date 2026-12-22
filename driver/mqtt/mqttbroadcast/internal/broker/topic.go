package broker

import (
	"strings"
)

// convertTopic converts an event name to MQTT topic format by
// replacing dots with slashes (topic separator) and asterisks
// with plus signs (single-level wildcard). Multi-level wildcards
// (hash) are left unchanged as they match MQTT conventions.
func convertTopic(event string) string {
	topic := strings.ReplaceAll(event, ".", "/")
	topic = strings.ReplaceAll(topic, "*", "+")

	return topic
}

// matchTopic checks if a message topic matches a subscription
// pattern, supporting MQTT wildcard semantics for single-level
// plus and multi-level hash wildcards.
func matchTopic(pattern, topic string) bool {
	if pattern == topic {
		return true
	}

	patternParts := strings.Split(pattern, "/")
	topicParts := strings.Split(topic, "/")

	return matchParts(patternParts, topicParts)
}

// matchParts recursively matches topic parts against pattern
// parts, handling plus for single-level and hash for multi-level
// wildcard matching according to MQTT topic filter rules.
func matchParts(pattern, topic []string) bool {
	if len(pattern) == 0 {
		return len(topic) == 0
	}

	if len(topic) == 0 {
		return pattern[0] == "#"
	}

	return matchNonEmptyParts(pattern, topic)
}

// matchNonEmptyParts matches a non-empty pattern against a non-empty topic.
func matchNonEmptyParts(pattern, topic []string) bool {
	if pattern[0] == "#" {
		return true
	}

	return matchPart(pattern, topic)
}

// matchPart matches one concrete or single-level wildcard topic part.
func matchPart(pattern, topic []string) bool {
	if pattern[0] == "+" {
		return matchParts(pattern[1:], topic[1:])
	}

	return pattern[0] == topic[0] && matchParts(pattern[1:], topic[1:])
}
