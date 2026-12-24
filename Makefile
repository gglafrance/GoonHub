.PHONY: dev mocks test test-race test-cover setup-test

setup-test:
	mkdir -p web/dist && touch web/dist/main.html

dev:
	@bash scripts/dev.sh

mocks: setup-test
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_user_repository.go -package=mocks goonhub/internal/data UserRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_scene_repository.go -package=mocks goonhub/internal/data SceneRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_explorer_repository.go -package=mocks goonhub/internal/data ExplorerRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_revoked_token_repository.go -package=mocks goonhub/internal/data RevokedTokenRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_user_settings_repository.go -package=mocks goonhub/internal/data UserSettingsRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_library_map_repository.go -package=mocks goonhub/internal/data LibraryMapRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_watch_later_repository.go -package=mocks goonhub/internal/data WatchLaterRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_nav_layout_repository.go -package=mocks goonhub/internal/data NavLayoutRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_whats_new_repository.go -package=mocks goonhub/internal/data WhatsNewRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_instance_appearance_repository.go -package=mocks goonhub/internal/data InstanceAppearanceRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_role_repository.go -package=mocks goonhub/internal/data RoleRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_permission_repository.go -package=mocks goonhub/internal/data PermissionRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_job_history_repository.go -package=mocks goonhub/internal/data JobHistoryRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_pool_config_repository.go -package=mocks goonhub/internal/data PoolConfigRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_job_schedule_repository.go -package=mocks goonhub/internal/data JobScheduleRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_processing_config_repository.go -package=mocks goonhub/internal/data ProcessingConfigRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_trigger_config_repository.go -package=mocks goonhub/internal/data TriggerConfigRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_tag_repository.go -package=mocks goonhub/internal/data TagRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_actor_repository.go -package=mocks goonhub/internal/data ActorRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_studio_repository.go -package=mocks goonhub/internal/data StudioRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_interaction_repository.go -package=mocks goonhub/internal/data InteractionRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_actor_interaction_repository.go -package=mocks goonhub/internal/data ActorInteractionRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_studio_interaction_repository.go -package=mocks goonhub/internal/data StudioInteractionRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_watch_history_repository.go -package=mocks goonhub/internal/data WatchHistoryRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_dlq_repository.go -package=mocks goonhub/internal/data DLQRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_retry_config_repository.go -package=mocks goonhub/internal/data RetryConfigRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_scene_phase_failure_repository.go -package=mocks goonhub/internal/data ScenePhaseFailureRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_saved_search_repository.go -package=mocks goonhub/internal/data SavedSearchRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_marker_repository.go -package=mocks goonhub/internal/data MarkerRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_marker_label_repository.go -package=mocks goonhub/internal/data MarkerLabelRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_search_config_repository.go -package=mocks goonhub/internal/data SearchConfigRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_playlist_repository.go -package=mocks goonhub/internal/data PlaylistRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_app_settings_repository.go -package=mocks goonhub/internal/data AppSettingsRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_share_link_repository.go -package=mocks goonhub/internal/data ShareLinkRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_duplicate_group_repository.go -package=mocks goonhub/internal/data DuplicateGroupRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_scene_copy_repository.go -package=mocks goonhub/internal/data SceneCopyRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_duplication_config_repository.go -package=mocks goonhub/internal/data DuplicationConfigRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_import_repository.go -package=mocks goonhub/internal/data ImportRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_saved_marker_filter_repository.go -package=mocks goonhub/internal/data SavedMarkerFilterRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_replay_heatmap_repository.go -package=mocks goonhub/internal/data ReplayHeatmapRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_library_health_repository.go -package=mocks goonhub/internal/data LibraryHealthRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_integrity_repository.go -package=mocks goonhub/internal/data IntegrityRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_fingerprint_analysis_repository.go -package=mocks goonhub/internal/data FingerprintAnalysisRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_segment_repository.go -package=mocks goonhub/internal/data SegmentRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_social_repository.go -package=mocks goonhub/internal/data SocialRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_invite_repository.go -package=mocks goonhub/internal/data InviteRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_privacy_repository.go -package=mocks goonhub/internal/data PrivacyRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_profile_repository.go -package=mocks goonhub/internal/data ProfileRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_presence_repository.go -package=mocks goonhub/internal/data PresenceRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_message_repository.go -package=mocks goonhub/internal/data MessageRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_torrent_repository.go -package=mocks goonhub/internal/data TorrentRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_torrent_link_repository.go -package=mocks goonhub/internal/data TorrentLinkRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_qbittorrent_settings_repository.go -package=mocks goonhub/internal/data QBittorrentSettingsRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_qbittorrent_client.go -package=mocks goonhub/internal/infrastructure/qbittorrent Client
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_torrent_ops_repository.go -package=mocks goonhub/internal/data TorrentOpsRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_torrent_seed_repository.go -package=mocks goonhub/internal/data TorrentSeedRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_tracker_index_repository.go -package=mocks goonhub/internal/data TrackerIndexRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_torrent_rss_follow_repository.go -package=mocks goonhub/internal/data TorrentRSSFollowRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_torrent_preview_repository.go -package=mocks goonhub/internal/data TorrentPreviewRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_audit_repository.go -package=mocks goonhub/internal/data AuditRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_webhook_repository.go -package=mocks goonhub/internal/data WebhookRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_activity_repository.go -package=mocks goonhub/internal/data ActivityRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_swipe_repository.go -package=mocks goonhub/internal/data SwipeRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_pmv_repository.go -package=mocks goonhub/internal/data PMVRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_duel_repository.go -package=mocks goonhub/internal/data DuelRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_tier_list_repository.go -package=mocks goonhub/internal/data TierListRepository
	go run go.uber.org/mock/mockgen -destination=internal/mocks/mock_tv_repository.go -package=mocks goonhub/internal/data TVRepository,TVScheduleEditor

# worker/ is a Go module of its own: ./... of the root does not cover it
test: mocks
	go test ./...
	cd worker && go test ./...

test-race: mocks
	go test -race ./...
	cd worker && go test -race ./...

test-cover: mocks
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out
