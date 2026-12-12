package com.iotflow.streamprocessor;

import java.math.BigDecimal;
import java.math.MathContext;
import java.math.RoundingMode;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.Comparator;
import java.util.HexFormat;
import java.util.Iterator;
import java.util.Map;

import tools.jackson.databind.JsonNode;

/**
 * SHA-256 over canonical JSON, byte-compatible with {@code computeChecksum} in packages/shared.
 *
 * <p>That function hashes the output of JavaScript's {@code JSON.stringify}, so numbers, string escapes and key order
 * must follow JavaScript's rules: {@code 21.0} is hashed as {@code 21}, for example.
 */
final class ManifestChecksum {

    /** JavaScript enumerates integer-like keys first, in numeric order, whatever order they were added in. */
    private static final Comparator<String> KEY_ORDER = (a, b) -> {
        long indexA = arrayIndex(a);
        long indexB = arrayIndex(b);
        if (indexA >= 0 && indexB >= 0) {
            return Long.compare(indexA, indexB);
        }
        if (indexA >= 0 || indexB >= 0) {
            return indexA >= 0 ? -1 : 1;
        }
        return a.compareTo(b);
    };

    private static final long MAX_ARRAY_INDEX = 4294967294L;

    private ManifestChecksum() {
    }

    static String compute(JsonNode data) {
        StringBuilder json = new StringBuilder();
        write(data, json);
        try {
            byte[] digest = MessageDigest.getInstance("SHA-256")
                    .digest(json.toString().getBytes(StandardCharsets.UTF_8));
            return HexFormat.of().formatHex(digest);
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }

    private static void write(JsonNode node, StringBuilder out) {
        if (node.isObject()) {
            out.append('{');
            Iterator<Map.Entry<String, JsonNode>> entries = node.properties().stream()
                    .sorted(Map.Entry.comparingByKey(KEY_ORDER)).iterator();
            while (entries.hasNext()) {
                Map.Entry<String, JsonNode> entry = entries.next();
                writeString(entry.getKey(), out);
                out.append(':');
                write(entry.getValue(), out);
                if (entries.hasNext()) {
                    out.append(',');
                }
            }
            out.append('}');
        } else if (node.isArray()) {
            out.append('[');
            for (int i = 0; i < node.size(); i++) {
                if (i > 0) {
                    out.append(',');
                }
                write(node.get(i), out);
            }
            out.append(']');
        } else if (node.isString()) {
            writeString(node.stringValue(), out);
        } else if (node.isNumber()) {
            out.append(formatNumber(node.numberValue().doubleValue()));
        } else {
            out.append(node.isBoolean() ? String.valueOf(node.booleanValue()) : "null");
        }
    }

    private static void writeString(String value, StringBuilder out) {
        out.append('"');
        for (int i = 0; i < value.length(); i++) {
            char c = value.charAt(i);
            switch (c) {
                case '"' -> out.append("\\\"");
                case '\\' -> out.append("\\\\");
                case '\b' -> out.append("\\b");
                case '\t' -> out.append("\\t");
                case '\n' -> out.append("\\n");
                case '\f' -> out.append("\\f");
                case '\r' -> out.append("\\r");
                default -> {
                    if (Character.isHighSurrogate(c) && i + 1 < value.length()
                            && Character.isLowSurrogate(value.charAt(i + 1))) {
                        out.append(c).append(value.charAt(++i));
                    } else if (c < 0x20 || Character.isSurrogate(c)) {
                        out.append(String.format("\\u%04x", (int) c));
                    } else {
                        out.append(c);
                    }
                }
            }
        }
        out.append('"');
    }

    /** ECMAScript {@code Number::toString}, with the {@code JSON.stringify} rule that non-finite numbers are null. */
    private static String formatNumber(double value) {
        if (!Double.isFinite(value)) {
            return "null";
        }
        if (value == 0) {
            return "0";
        }

        BigDecimal shortest = shortestDecimal(Math.abs(value));
        String digits = shortest.unscaledValue().toString();
        // The decimal point sits after this many digits.
        int point = digits.length() - shortest.scale();

        StringBuilder out = new StringBuilder(value < 0 ? "-" : "");
        if (point > 21 || point <= -6) {
            out.append(digits.charAt(0));
            if (digits.length() > 1) {
                out.append('.').append(digits, 1, digits.length());
            }
            out.append('e').append(point > 0 ? "+" : "-").append(Math.abs(point - 1));
        } else if (point <= 0) {
            out.append("0.").append("0".repeat(-point)).append(digits);
        } else if (point >= digits.length()) {
            out.append(digits).append("0".repeat(point - digits.length()));
        } else {
            out.append(digits, 0, point).append('.').append(digits, point, digits.length());
        }
        return out.toString();
    }

    /**
     * The shortest decimal that reads back as {@code value}. {@link Double#toString(double)} gives this, except that it
     * never shortens below two digits ({@code 4.9E-324}, where JavaScript prints {@code 5e-324}).
     */
    private static BigDecimal shortestDecimal(double value) {
        BigDecimal decimal = new BigDecimal(Double.toString(value)).stripTrailingZeros();
        if (decimal.precision() == 2) {
            BigDecimal oneDigit = decimal.round(new MathContext(1, RoundingMode.HALF_EVEN)).stripTrailingZeros();
            if (oneDigit.doubleValue() == value) {
                return oneDigit;
            }
        }
        return decimal;
    }

    private static long arrayIndex(String key) {
        if (key.isEmpty() || key.length() > 10 || (key.length() > 1 && key.charAt(0) == '0')
                || !key.chars().allMatch(c -> c >= '0' && c <= '9')) {
            return -1;
        }
        long index = Long.parseLong(key);
        return index <= MAX_ARRAY_INDEX ? index : -1;
    }
}
