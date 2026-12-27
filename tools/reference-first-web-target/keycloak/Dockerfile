# Keycloak 26.2.5 and Temurin 21. Compile only against the deployed SPI.
FROM quay.io/keycloak/keycloak@sha256:4883630ef9db14031cde3e60700c9a9a8eaf1b5c24db1589d6a2d43de38ba2a9 AS keycloak
FROM eclipse-temurin@sha256:c07bb82e004a166b5d3d63b84ad70e2e822f228505e2e0c0b8dfdc2890d22f13 AS build
WORKDIR /build
COPY --from=keycloak /opt/keycloak/lib/lib/main/org.keycloak.keycloak-*.jar lib/
COPY --from=keycloak /opt/keycloak/lib/lib/main/org.infinispan.*.jar /opt/keycloak/lib/lib/main/org.jgroups.*.jar lib/
COPY EndDisabledSessions.java WriterClusterView.java .
RUN mkdir -p classes/META-INF/services && \
    javac -proc:none -cp 'lib/*' -d classes EndDisabledSessions.java WriterClusterView.java && \
    echo tei.keycloak.EndDisabledSessions > classes/META-INF/services/org.keycloak.events.EventListenerProviderFactory && \
    echo tei.keycloak.WriterClusterView > classes/META-INF/services/org.keycloak.protocol.ProtocolMapper && \
    jar cf provider.jar -C classes .

FROM keycloak
COPY --from=build --chown=keycloak:keycloak /build/provider.jar /opt/keycloak/providers/tei-end-disabled-sessions.jar
