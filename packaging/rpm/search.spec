Name:           search
Version:        1.0.0
Release:        1%{?dist}
Summary:        A fast file search indexer using SQLite FTS5

License:        MIT
URL:            https://github.com/wtasg/search

# No build requirements - we use pre-built binary
BuildArch:      x86_64

%description
Search is a fast file search tool that indexes local files
and their content into a SQLite database with full-text search capabilities.
It uses SQLite FTS5 for efficient full-text search and supports
incremental indexing with change detection.

# Disable debug package and build-id
%define debug_package %{nil}
%define _build_id_links none

%install
mkdir -p %{buildroot}%{_bindir}
install -m 755 %{_sourcedir}/search %{buildroot}%{_bindir}/search

%files
%{_bindir}/search

%changelog
* Sat Dec 21 2024 Search Team <search@example.com> - 1.0.0-1
- Initial package release
