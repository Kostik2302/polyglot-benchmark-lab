FROM maven:3.9.9-eclipse-temurin-21 AS builder
WORKDIR /src
COPY pom.xml .
RUN mvn -q dependency:go-offline
COPY src ./src
RUN mvn -q package

FROM eclipse-temurin:21-jre-alpine
RUN addgroup -S benchmark && adduser -S benchmark -G benchmark
WORKDIR /app
COPY --from=builder /src/target/java-target-1.0.0.jar app.jar
USER benchmark
EXPOSE 8080
ENTRYPOINT ["java", "-XX:MaxRAMPercentage=75", "-jar", "app.jar"]
