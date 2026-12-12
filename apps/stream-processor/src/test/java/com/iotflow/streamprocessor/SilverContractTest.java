package com.iotflow.streamprocessor;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.io.IOException;
import java.io.InputStream;
import java.util.stream.Stream;

import org.junit.jupiter.api.Named;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.Arguments;
import org.junit.jupiter.params.provider.MethodSource;
import org.junit.jupiter.params.provider.ValueSource;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

/** Runs the fixtures in packages/shared/fixtures, which the TypeScript contract tests also run. */
class SilverContractTest {

    private static final JsonMapper JSON = JsonMapper.shared();

    private final EventTransformer transformer = new EventTransformer();

    @ParameterizedTest
    @MethodSource
    void acceptedEventBecomesSilverRecord(String message, TelemetryRecord expected) {
        assertThat(transformer.transform(message)).isEqualTo(expected);
    }

    static Stream<Arguments> acceptedEventBecomesSilverRecord() throws IOException {
        return fixtures("events").filter(event -> !event.get("record").isNull())
                .map(event -> Arguments.of(
                        Named.of(event.get("name").asString(), event.get("message").asString()),
                        JSON.treeToValue(event.get("record"), TelemetryRecord.class)));
    }

    @ParameterizedTest
    @MethodSource
    void invalidEventIsRejected(String message) {
        assertThatThrownBy(() -> transformer.transform(message)).isInstanceOf(InvalidEventException.class);
    }

    static Stream<Arguments> invalidEventIsRejected() throws IOException {
        return fixtures("events").filter(event -> event.get("record").isNull())
                .map(event -> Arguments.of(Named.of(event.get("name").asString(), event.get("message").asString())));
    }

    @ParameterizedTest
    @MethodSource
    void checksumMatchesTypeScript(String json, String checksum) {
        assertThat(ManifestChecksum.compute(JSON.readTree(json))).isEqualTo(checksum);
    }

    static Stream<Arguments> checksumMatchesTypeScript() throws IOException {
        return fixtures("checksums").map(fixture -> Arguments.of(
                Named.of(fixture.get("name").asString(), fixture.get("json").asString()),
                fixture.get("checksum").asString()));
    }

    @ParameterizedTest
    @ValueSource(strings = {"checksum", "schema version", "deviceId"})
    void rejectionSaysWhatIsWrong(String reason) throws IOException {
        String fixture = switch (reason) {
            case "checksum" -> "checksum mismatch";
            case "schema version" -> "unsupported manifest schema version";
            default -> "manifest deviceId differs from the event";
        };
        String message = fixtures("events").filter(event -> event.get("name").asString().equals(fixture))
                .findFirst().orElseThrow().get("message").asString();

        assertThatThrownBy(() -> transformer.transform(message)).hasMessageContaining(reason);
    }

    private static Stream<JsonNode> fixtures(String group) throws IOException {
        try (InputStream file = SilverContractTest.class.getResourceAsStream("/silver-contract.json")) {
            return JSON.readTree(file).get(group).valueStream();
        }
    }
}
