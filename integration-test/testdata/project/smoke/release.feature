Feature: Release

  Scenario: Release publishes the version from the commit
    Given the project "{{ .Parameters.project }}"
    And a new branch matching "release/*" based on "main"
    And the npm package version is staged as "{{ .Parameters.version }}"
    When a commit is pushed
    Then job "publish" log should contain "{{ .Parameters.version }}"
    And job "publish" log should contain "{{ .Git.Commit.ShortSHA | upper }}"
