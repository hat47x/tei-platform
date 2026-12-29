package tei.keycloak;

import org.keycloak.Config;
import org.keycloak.events.Event;
import org.keycloak.events.EventListenerProvider;
import org.keycloak.events.EventListenerProviderFactory;
import org.keycloak.events.admin.AdminEvent;
import org.keycloak.events.admin.OperationType;
import org.keycloak.events.admin.ResourceType;
import org.keycloak.models.KeycloakSession;
import org.keycloak.models.KeycloakSessionFactory;
import org.keycloak.models.RealmModel;
import org.keycloak.models.UserModel;

// Realm opt-in. Read the updated user in the admin transaction; do not rely
// on recording admin event representations (which can include private data).
public final class EndDisabledSessions implements EventListenerProviderFactory {
    @Override public String getId() { return "tei-end-disabled-sessions"; }
    @Override public void init(Config.Scope config) {}
    @Override public void postInit(KeycloakSessionFactory factory) {}
    @Override public void close() {}

    @Override
    public EventListenerProvider create(KeycloakSession session) {
        return new EventListenerProvider() {
            @Override public void close() {}
            @Override public void onEvent(Event event) {}

            @Override
            public void onEvent(AdminEvent event, boolean includeRepresentation) {
                if (event.getError() != null || event.getResourceType() != ResourceType.USER
                        || event.getOperationType() != OperationType.UPDATE) {
                    return;
                }
                String path = event.getResourcePath();
                if (path == null || !path.startsWith("users/")) {
                    return;
                }
                String id = path.substring("users/".length());
                if (id.isEmpty() || id.contains("/")) {
                    return; // Exclude nested resources, e.g. credentials.
                }
                try {
                    RealmModel realm = session.realms().getRealm(event.getRealmId());
                    UserModel user = session.users().getUserById(realm, id);
                    if (user == null) {
                        throw new IllegalStateException("Cannot resolve updated user");
                    }
                    if (!user.isEnabled()) {
                        session.sessions().removeUserSessions(realm, user);
                    }
                } catch (RuntimeException failure) {
                    // A logged listener exception alone does not veto the update.
                    session.getTransactionManager().setRollbackOnly();
                    throw failure;
                }
            }
        };
    }
}
