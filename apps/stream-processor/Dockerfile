# Build context: the repository root, like the other services, so the root .dockerignore applies.
FROM eclipse-temurin:21-jdk AS build
WORKDIR /build
COPY apps/stream-processor/mvnw apps/stream-processor/pom.xml ./
COPY apps/stream-processor/.mvn .mvn
RUN ./mvnw -B -q dependency:go-offline
COPY apps/stream-processor/src src
RUN ./mvnw -B -q package -DskipTests \
    && cp target/stream-processor-*.jar /build/app.jar

FROM eclipse-temurin:21-jre
RUN useradd --system --uid 10001 --no-create-home app
WORKDIR /app
COPY --from=build /build/app.jar app.jar
USER app
ENTRYPOINT ["java", "-jar", "app.jar"]
