import { Fragment, lazy, Suspense, type ReactNode } from "react";
import { Navigate, Route, Routes, useLocation } from "react-router";
import { AppProvider } from "@/context/app-context";
import { PlaylistProvider } from "@/context/playlist-context";
import {
  AppShell,
  RequireOwner,
  RequireUser,
} from "@/components/layout/AppShell";
import { PageLoading } from "@/components/States";
import { PageErrorBoundary } from "@/components/PageErrorBoundary";
import Login from "@/pages/Login";
import Logout from "@/pages/Logout";
import RegistrationsDisabled from "@/pages/RegistrationsDisabled";
import NotFound from "@/pages/NotFound";

// Pages are split per route; charts (Recharts) load only where used.
const Home = lazy(() => import("@/pages/Home"));
const AllStats = lazy(() => import("@/pages/AllStats"));
const TopSongs = lazy(() => import("@/pages/TopSongs"));
const TopArtists = lazy(() => import("@/pages/TopArtists"));
const TopAlbums = lazy(() => import("@/pages/TopAlbums"));
const TopGenres = lazy(() => import("@/pages/TopGenres"));
const Sessions = lazy(() => import("@/pages/Sessions"));
const Affinity = lazy(() => import("@/pages/Affinity"));
const AffinityResult = lazy(() => import("@/pages/AffinityResult"));
const ArtistPage = lazy(() => import("@/pages/ArtistPage"));
const AlbumPage = lazy(() => import("@/pages/AlbumPage"));
const SongPage = lazy(() => import("@/pages/SongPage"));
const Skips = lazy(() => import("@/pages/Skips"));
const OnThisDay = lazy(() => import("@/pages/OnThisDay"));
const NewReleases = lazy(() => import("@/pages/NewReleases"));
const Podcasts = lazy(() => import("@/pages/Podcasts"));
const Superlikes = lazy(() => import("@/pages/Superlikes"));
const Settings = lazy(() => import("@/pages/settings/Settings"));
const Cleanup = lazy(() => import("@/pages/Cleanup"));
const Backups = lazy(() => import("@/pages/Backups"));
const BackupPlaylist = lazy(() => import("@/pages/BackupPlaylist"));
const Rediscover = lazy(() => import("@/pages/Rediscover"));
const Calendar = lazy(() => import("@/pages/Calendar"));
const Sources = lazy(() => import("@/pages/Sources"));
const SourceDetail = lazy(() => import("@/pages/SourceDetail"));
const SpotifyTop = lazy(() => import("@/pages/SpotifyTop"));
const Story = lazy(() => import("@/pages/Story"));
const Reports = lazy(() => import("@/pages/Reports"));
const ReportView = lazy(() => import("@/pages/ReportView"));

function Private({
  children,
  owner,
  bare,
}: {
  children: ReactNode;
  owner?: boolean;
  /** Without the header and navigation (full screen pages). */
  bare?: boolean;
}) {
  const { pathname } = useLocation();
  const Shell = bare ? Fragment : AppShell;
  return (
    <RequireUser>
      <Shell>
        <PageErrorBoundary path={pathname}>
          <Suspense fallback={<PageLoading />}>
            {owner ? <RequireOwner>{children}</RequireOwner> : children}
          </Suspense>
        </PageErrorBoundary>
      </Shell>
    </RequireUser>
  );
}

export default function App() {
  return (
    <AppProvider>
      <PlaylistProvider>
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route path="/logout" element={<Logout />} />
          <Route
            path="/registrations-disabled"
            element={<RegistrationsDisabled />}
          />
          <Route
            path="/"
            element={
              <Private>
                <Home />
              </Private>
            }
          />
          <Route
            path="/all"
            element={
              <Private>
                <AllStats />
              </Private>
            }
          />
          <Route
            path="/sessions"
            element={
              <Private>
                <Sessions />
              </Private>
            }
          />
          <Route
            path="/skips"
            element={
              <Private>
                <Skips />
              </Private>
            }
          />
          <Route
            path="/podcasts"
            element={
              <Private>
                <Podcasts />
              </Private>
            }
          />
          <Route
            path="/superlikes"
            element={
              <Private owner>
                <Superlikes />
              </Private>
            }
          />
          <Route
            path="/calendar"
            element={
              <Private>
                <Calendar />
              </Private>
            }
          />
          <Route
            path="/on-this-day"
            element={
              <Private>
                <OnThisDay />
              </Private>
            }
          />
          <Route
            path="/sources"
            element={
              <Private>
                <Sources />
              </Private>
            }
          />
          <Route
            path="/sources/detail"
            element={
              <Private>
                <SourceDetail />
              </Private>
            }
          />
          <Route
            path="/spotify-top"
            element={
              <Private>
                <SpotifyTop />
              </Private>
            }
          />
          <Route
            path="/story"
            element={
              <Private bare>
                <Story />
              </Private>
            }
          />
          <Route
            path="/reports"
            element={
              <Private owner>
                <Reports />
              </Private>
            }
          />
          <Route
            path="/reports/:id"
            element={
              <Private owner>
                <ReportView />
              </Private>
            }
          />
          <Route
            path="/rediscover"
            element={
              <Private>
                <Rediscover />
              </Private>
            }
          />
          <Route
            path="/new-releases"
            element={
              <Private owner>
                <NewReleases />
              </Private>
            }
          />
          <Route
            path="/cleanup"
            element={
              <Private owner>
                <Cleanup />
              </Private>
            }
          />
          <Route
            path="/cleanup/:sourceId"
            element={
              <Private owner>
                <Cleanup />
              </Private>
            }
          />
          <Route
            path="/backups"
            element={
              <Private owner>
                <Backups />
              </Private>
            }
          />
          <Route
            path="/backups/:playlistId"
            element={
              <Private owner>
                <BackupPlaylist />
              </Private>
            }
          />
          <Route
            path="/backups/:playlistId/:versionId"
            element={
              <Private owner>
                <BackupPlaylist />
              </Private>
            }
          />
          <Route
            path="/top/songs"
            element={
              <Private>
                <TopSongs />
              </Private>
            }
          />
          <Route
            path="/top/artists"
            element={
              <Private>
                <TopArtists />
              </Private>
            }
          />
          <Route
            path="/top/albums"
            element={
              <Private>
                <TopAlbums />
              </Private>
            }
          />
          <Route
            path="/top/genres"
            element={
              <Private>
                <TopGenres />
              </Private>
            }
          />
          <Route
            path="/collaborative/affinity"
            element={
              <Private owner>
                <Affinity />
              </Private>
            }
          />
          <Route
            path="/collaborative/top/:type/:mode"
            element={
              <Private owner>
                <AffinityResult />
              </Private>
            }
          />
          <Route
            path="/artist/:id"
            element={
              <Private>
                <ArtistPage />
              </Private>
            }
          />
          <Route
            path="/album/:id"
            element={
              <Private>
                <AlbumPage />
              </Private>
            }
          />
          <Route
            path="/song/:id"
            element={
              <Private>
                <SongPage />
              </Private>
            }
          />
          <Route
            path="/settings"
            element={<Navigate to="/settings/account" replace />}
          />
          <Route
            path="/settings/:tab"
            element={
              <Private owner>
                <Settings />
              </Private>
            }
          />
          <Route
            path="*"
            element={
              <Private>
                <NotFound />
              </Private>
            }
          />
        </Routes>
      </PlaylistProvider>
    </AppProvider>
  );
}
