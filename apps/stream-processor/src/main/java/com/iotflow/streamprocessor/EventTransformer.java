package com.iotflow.streamprocessor;

import java.util.Map;
import java.util.Set;
import java.util.function.Predicate;
import java.util.regex.Pattern;

import org.springframework.stereotype.Component;
import tools.jackson.core.JacksonException;
import tools.jackson.databind.DeserializationFeature;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

/**
 * Bronze to Silver: validates a gateway event against the shared contract (manifest, checksum, device schema) and
 * flattens it into one {@link TelemetryRecord}.
 *
 * <p>The contract is owned by packages/shared. This is its Java counterpart, kept in step by the fixtures in
 * packages/shared/fixtures.
 */
@Component
public class EventTransformer {

    /** Schema version of an event that arrives without a manifest ({@code CURRENT_SCHEMA_VERSION}). */
    private static final String CURRENT_SCHEMA_VERSION = "1.0.0";
    private static final Set<String> SUPPORTED_SCHEMA_VERSIONS = Set.of(CURRENT_SCHEMA_VERSION);

    private static final Predicate<JsonNode> NUMBER =
            value -> value.isNumber() && Double.isFinite(value.numberValue().doubleValue());
    private static final Predicate<JsonNode> NON_NEGATIVE =
            NUMBER.and(value -> value.numberValue().doubleValue() >= 0);
    private static final Predicate<JsonNode> PERCENTAGE =
            NON_NEGATIVE.and(value -> value.numberValue().doubleValue() <= 100);

    /** Measurements each device type must report ({@code DeviceSchemas}). */
    private static final Map<String, Map<String, Predicate<JsonNode>>> DEVICE_SCHEMAS = Map.of(
            "temperature_humidity", Map.of("temperature", NUMBER, "humidity", PERCENTAGE),
            "motion", Map.of("detected", JsonNode::isBoolean),
            "door", Map.of("state", value -> value.isString() && Set.of("open", "closed").contains(value.stringValue())),
            "power_meter", Map.of("voltage", NON_NEGATIVE, "current", NON_NEGATIVE, "watts", NON_NEGATIVE));

    /** Same rule as zod's {@code z.iso.datetime()}: a real calendar date, UTC only, seconds optional. */
    private static final Pattern ISO_DATETIME = Pattern.compile(
            "(?:(?:\\d\\d[2468][048]|\\d\\d[13579][26]|\\d\\d0[48]|[02468][048]00|[13579][26]00)-02-29"
                    + "|\\d{4}-(?:(?:0[13578]|1[02])-(?:0[1-9]|[12]\\d|3[01])"
                    + "|(?:0[469]|11)-(?:0[1-9]|[12]\\d|30)"
                    + "|02-(?:0[1-9]|1\\d|2[0-8])))"
                    + "T(?:[01]\\d|2[0-3]):[0-5]\\d(?::[0-5]\\d(?:\\.\\d+)?)?Z");

    private static final Pattern SHA256 = Pattern.compile("[a-f0-9]{64}");

    private final JsonMapper json = JsonMapper.builder()
            .enable(DeserializationFeature.FAIL_ON_TRAILING_TOKENS)
            .build();

    /** @throws InvalidEventException if the message does not satisfy the contract */
    public TelemetryRecord transform(String message) {
        JsonNode event = parse(message);

        String deviceId = requireText(event, "deviceId");
        String recordedAt = requireDatetime(event, "recordedAt");
        String receivedAt = requireDatetime(event, "receivedAt");
        requireText(event, "topic");
        String deviceType = requireText(event, "deviceType");

        Map<String, Predicate<JsonNode>> schema = DEVICE_SCHEMAS.get(deviceType);
        require(schema != null, "Unsupported device type: " + deviceType);

        String schemaVersion = event.has("manifest") ? verifyManifest(event) : CURRENT_SCHEMA_VERSION;

        JsonNode data = event.path("data");
        schema.forEach((field, isValid) -> require(isValid.test(data.path(field)),
                "Invalid or missing measurement for " + deviceType + ": " + field));

        // Only fields of this device type's schema are read; anything else the device sent is dropped.
        return new TelemetryRecord(deviceId, deviceType, schemaVersion, recordedAt, receivedAt,
                number(schema, data, "temperature"),
                number(schema, data, "humidity"),
                schema.containsKey("detected") ? data.get("detected").booleanValue() : null,
                schema.containsKey("state") ? data.get("state").stringValue() : null,
                number(schema, data, "voltage"),
                number(schema, data, "current"),
                number(schema, data, "watts"));
    }

    private JsonNode parse(String message) {
        JsonNode event;
        try {
            event = json.readTree(message);
        } catch (JacksonException e) {
            throw new InvalidEventException("Event is not valid JSON", e);
        }
        require(event.isObject(), "Event is not a JSON object");
        return event;
    }

    /** Checks the manifest against the event it accompanies and returns its schema version. */
    private static String verifyManifest(JsonNode event) {
        JsonNode manifest = event.get("manifest");

        String version = requireText(manifest, "schemaVersion");
        require(SUPPORTED_SCHEMA_VERSIONS.contains(version), "Unsupported manifest schema version: " + version);

        for (String field : new String[] {"deviceId", "deviceType", "recordedAt"}) {
            require(event.get(field).equals(manifest.get(field)), "Manifest " + field + " does not match event");
        }

        if (manifest.has("integrity")) {
            JsonNode integrity = manifest.get("integrity");
            require("sha256".equals(requireText(integrity, "algorithm")), "Unsupported manifest checksum algorithm");
            String checksum = requireText(integrity, "checksum");
            require(SHA256.matcher(checksum).matches(), "Malformed manifest checksum");
            require(checksum.equals(ManifestChecksum.compute(event.path("data"))),
                    "Manifest checksum does not match payload data");
        }
        return version;
    }

    private static Double number(Map<String, ?> schema, JsonNode data, String field) {
        return schema.containsKey(field) ? data.get(field).numberValue().doubleValue() : null;
    }

    private static String requireText(JsonNode object, String field) {
        JsonNode value = object.path(field);
        require(value.isString() && !value.stringValue().isEmpty(), "Missing or invalid field: " + field);
        return value.stringValue();
    }

    private static String requireDatetime(JsonNode object, String field) {
        String value = requireText(object, field);
        require(ISO_DATETIME.matcher(value).matches(), "Not an ISO 8601 UTC datetime: " + field);
        return value;
    }

    private static void require(boolean condition, String message) {
        if (!condition) {
            throw new InvalidEventException(message);
        }
    }
}
