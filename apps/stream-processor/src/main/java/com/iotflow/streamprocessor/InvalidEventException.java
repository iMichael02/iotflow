package com.iotflow.streamprocessor;

/** A message that does not satisfy the shared telemetry contract. Retrying it cannot succeed. */
public class InvalidEventException extends RuntimeException {

    public InvalidEventException(String message) {
        super(message);
    }

    public InvalidEventException(String message, Throwable cause) {
        super(message, cause);
    }
}
