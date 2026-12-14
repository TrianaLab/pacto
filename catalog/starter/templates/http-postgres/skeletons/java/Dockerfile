# The service's image: built with Maven on Java 21, run on the Java 21
# runtime as a non-root user. docker build -t service . from the service root.
FROM maven:3.9-eclipse-temurin-21 AS build
WORKDIR /src
COPY pom.xml .
# Maven Central drops connections now and then: the resolver retries each
# request, the download gets three quiet tries and a fourth that prints why.
RUN for try in 1 2 3; do \
      mvn -B -q -Daether.connector.http.retryHandler.count=5 dependency:go-offline && exit 0; \
      sleep $((try * 10)); \
    done; mvn -B -Daether.connector.http.retryHandler.count=5 dependency:go-offline
COPY src ./src
RUN mvn -B -q -Daether.connector.http.retryHandler.count=5 -DskipTests package

FROM eclipse-temurin:21-jre
COPY --from=build /src/target/service.jar /service.jar
USER 65532
EXPOSE 8080
ENTRYPOINT ["java", "-jar", "/service.jar"]
