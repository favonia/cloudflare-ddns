package pp

// ID is the identifier of a message.
type ID int

// All the registered hints.
const (
	MessageUpdateDockerTemplate                 ID = iota // PUID or PGID was used
	MessageAuthTokenNewPrefix                             // "CF_*" to "CLOUDFLARE_*"
	MessageIP4DetectionFails                              // How to turn off IPv4
	MessageIP6DetectionFails                              // How to set up IPv6 or turn it off
	MessageIP4DetectionFilterEmpties                      // How to check an IPv4 detection filter
	MessageIP6DetectionFilterEmpties                      // How to check an IPv6 detection filter
	MessageIP4MappedIP6Address                            // IPv4-mapped IPv6 addresses are bad for AAAA records
	MessageDOHRefused                                     // A DoH resolver refused an IP detection query
	MessageDetectionTimeouts                              // Longer detection timeout
	MessageUpdateTimeouts                                 // Longer update timeout
	MessageRecordPermission                               // Permissions to update DNS tokens
	MessageWAFListPermission                              // Permissions to update WAF lists
	MessageExperimentalWAF                                // New feature introduced in 1.14.0 on 2024/8/25
	MessageExperimentalLocalWithInterface                 // New feature introduced in 1.15.0
	MessageExperimentalMultipleAddressesURL               // Multi-address URL response introduced in 1.16.0
	MessageExperimentalMultipleAddressesFile              // Multi-address file content introduced in 1.16.0
	MessageExperimentalHostID6                            // DNS host-ID derivation
	MessageExperimentalDetectionFilters                   // Detection filters
	MessageRetiredCustomCloudflareTraceProvider           // Removed custom Cloudflare trace provider
	MessageUndocumentedDebugUnavailableProvider           // Undocumented debug provider
	MessageHostID6MACPrefix                               // mac(...) host IDs need a /64 prefix
	MessageHostID6WAFItemsPreserved                       // Host-ID incompatibility preserved IPv6 WAF list items
)
