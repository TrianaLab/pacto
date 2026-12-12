# The worker's image: built with Maven on Java 21, run on the Java 21
# runtime as a non-root user. docker build -t worker . from the service root.
FROM maven:3.9-eclipse-temurin-21 AS build
WORKDIR /src
COPY pom.xml .
RUN mvn -q dependency:go-offline
COPY src ./src
RUN mvn -q -DskipTests package

FROM eclipse-temurin:21-jre
COPY --from=build /src/target/worker.jar /worker.jar
USER 65532
ENTRYPOINT ["java", "-jar", "/worker.jar"]
