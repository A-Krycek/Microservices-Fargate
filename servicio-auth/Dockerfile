FROM maven:3.9-eclipse-temurin-21 AS compilador
WORKDIR /srv
COPY pom.xml ServidorAuth.java ./
RUN mvn -B org.apache.maven.plugins:maven-dependency-plugin:3.7.0:copy-dependencies -DoutputDirectory=jars && javac -cp "jars/*" ServidorAuth.java

FROM eclipse-temurin:21-jre
WORKDIR /srv
COPY --from=compilador /srv/ServidorAuth.class .
COPY --from=compilador /srv/jars ./jars
ENV SQLITE_FILE=/datos/auth.db
EXPOSE 8001
CMD ["java", "-XX:+UseSerialGC", "-Xss256k", "-Xms16m", "-Xmx256m", "-cp", ".:jars/*", "ServidorAuth"]
