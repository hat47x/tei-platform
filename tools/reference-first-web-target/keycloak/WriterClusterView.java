package tei.keycloak;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.HexFormat;
import java.util.List;
import org.infinispan.remoting.transport.jgroups.JGroupsTransport;
import org.jgroups.View;
import org.jgroups.util.UUID;
import org.keycloak.connections.infinispan.InfinispanConnectionProvider;
import org.keycloak.models.ClientSessionContext;
import org.keycloak.models.KeycloakSession;
import org.keycloak.models.ProtocolMapperModel;
import org.keycloak.models.UserSessionModel;
import org.keycloak.protocol.oidc.mappers.AbstractOIDCProtocolMapper;
import org.keycloak.protocol.oidc.mappers.OIDCIDTokenMapper;
import org.keycloak.protocol.oidc.mappers.UserInfoTokenMapper;
import org.keycloak.provider.ProviderConfigProperty;
import org.keycloak.models.session.UserSessionPersisterProvider;
import org.keycloak.representations.AccessToken;
import org.keycloak.storage.UserStoragePrivateUtil;
import org.keycloak.representations.IDToken;

// Opt-in for the embedded two-node writer realm. Never cache the view in
// UserSessionModel: UserInfo must observe the live channel on each request.
public final class WriterClusterView extends AbstractOIDCProtocolMapper
        implements OIDCIDTokenMapper, UserInfoTokenMapper {
    @Override public String getId() { return "tei-writer-cluster-view"; }
    @Override public String getDisplayType() { return "Writer cluster view"; }
    @Override public String getDisplayCategory() { return "Token mapper"; }
    @Override public String getHelpText() { return "Bind writer login to a two-member Keycloak cluster view."; }
    @Override public List<ProviderConfigProperty> getConfigProperties() { return List.of(); }

    // Only UserInfo runs this check. A fresh code exchange may not yet
    // have committed the session which the next request must observe.
    @Override
    public AccessToken transformUserInfoToken(AccessToken token, ProtocolMapperModel model,
                                             KeycloakSession session, UserSessionModel user,
                                             ClientSessionContext client) {
        AccessToken result = super.transformUserInfoToken(token, model, session, user, client);
        var realm = session.getContext().getRealm();
        var store = session.getProvider(UserSessionPersisterProvider.class);
        // The pinned JPA persister queries the online row on this request.
        // Neither a cached user nor a current cluster view proves it exists.
        UserSessionModel stored = store.loadUserSession(realm, user.getId(), false);
        boolean current = stored != null && user.getId().equals(stored.getId())
                && realm.getId().equals(stored.getRealm().getId())
                && stored.getUser() != null && user.getUser().getId().equals(stored.getUser().getId());
        // A stale login node may even create a new session while the account
        // is disabled. Check the local account through the backing provider.
        if (current) {
            var account = UserStoragePrivateUtil.userLocalStorage(session)
                    .getUserById(realm, user.getUser().getId());
            current = account != null && account.isEnabled();
        }
        result.getOtherClaims().put("tei_writer_online", current);
        return result;
    }

    @Override
    protected void setClaim(IDToken token, ProtocolMapperModel model, UserSessionModel user,
                            KeycloakSession session, ClientSessionContext client) {
        var cache = session.getProvider(InfinispanConnectionProvider.class)
                .getCache(InfinispanConnectionProvider.WORK_CACHE_NAME);
        var rpc = cache.getAdvancedCache().getRpcManager();
        if (rpc == null || !(rpc.getTransport() instanceof JGroupsTransport transport)) return;
        View view = transport.getChannel().getView();
        if (view == null || view.size() != 2) return;

        // A merge may preserve both members. A cold start may reuse a view
        // number. Use the actual channel UUIDs and generation from ONE view.
        StringBuilder generation = new StringBuilder().append(view.getViewId().getId());
        for (var member : view.getMembers()) {
            if (!(member instanceof UUID id)) return;
            generation.append('/').append(id.toStringLong());
        }
        try {
            byte[] digest = MessageDigest.getInstance("SHA-256")
                    .digest(generation.toString().getBytes(StandardCharsets.UTF_8));
            token.getOtherClaims().put("tei_writer_view", HexFormat.of().formatHex(digest));
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }
}
