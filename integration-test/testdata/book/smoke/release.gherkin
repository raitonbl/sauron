Feature: Release

  Scenario: Release publishes the version from the commit
    Given the project "{{ .Parameters.project }}"
    And the workflow engine "gitlab-ci"
    And a new branch matching "release/*" based on "main"
    And the npm package version is staged as "{{ .Parameters.version }}"
    When a commit is pushed
    Then the log of job "publish" should contain "{{ .Parameters.version }}"
    And the log of job "publish" should contain "{{ .Git.Commit.ShortSHA | upper }}"
