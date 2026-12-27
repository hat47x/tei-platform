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
